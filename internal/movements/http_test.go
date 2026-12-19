package movements

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeStore struct {
	movements []Movement
	hashes    map[string]bool
	lastFilt  ListFilter
	err       error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		movements: []Movement{},
		hashes:    map[string]bool{},
	}
}

func (f *fakeStore) FindExistingHashes(_ context.Context, hashes []string) (map[string]bool, error) {
	if f.err != nil {
		return nil, f.err
	}
	found := make(map[string]bool)
	for _, h := range hashes {
		if f.hashes[h] {
			found[h] = true
		}
	}
	return found, nil
}

func (f *fakeStore) InsertBatch(_ context.Context, ms []Movement) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	inserted := 0
	for _, m := range ms {
		if f.hashes[m.NaturalKeyHash] {
			continue
		}
		f.hashes[m.NaturalKeyHash] = true
		m.ID = fmt.Sprintf("id-%d", len(f.movements)+1)
		f.movements = append(f.movements, m)
		inserted++
	}
	return inserted, nil
}

func (f *fakeStore) List(_ context.Context, filter ListFilter) (ListResult, error) {
	if f.err != nil {
		return ListResult{}, f.err
	}
	valid, err := ValidateListFilter(filter)
	if err != nil {
		return ListResult{}, err
	}
	f.lastFilt = valid
	return ListResult{
		Movements:      f.movements,
		IncomeTotalBRL: "125.00",
		Tickers:        []string{"HGLG11", "PETR4"},
	}, nil
}

func newMultipartUpload(t *testing.T, filename string, content []byte) (*http.Request, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("arquivo", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("Write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/movements/import", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	return req, mw.FormDataContentType()
}

func TestHTTPPreviewConfirmAndDiscard(t *testing.T) {
	fs := newFakeStore()
	h := NewHTTPHandler(fs)
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	// Pré-popula um dividendo que já existe no banco para validar contagem de duplicatas na prévia.
	existing := mustBuildMovement(t, RawRow{
		Date:           "15/03/2026",
		Direction:      "Credito",
		MovementType:   "Dividendo",
		Product:        "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
		Institution:    "XP INVESTIMENTOS CCTVM S/A",
		Quantity:       "100",
		UnitPrice:      "-",
		OperationValue: "125,00",
	})
	if _, err := fs.InsertBatch(context.Background(), []Movement{existing}); err != nil {
		t.Fatal(err)
	}

	xlsxBytes := buildTestXLSX(t, RequiredHeaders, [][]any{
		{"Credito", "10/03/2026", "Transferência - Liquidação", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "XP INVESTIMENTOS CCTVM S/A", "100", "35,50", "3.550,00"},
		{"Credito", "15/03/2026", "Dividendo", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "XP INVESTIMENTOS CCTVM S/A", "100", "-", "125,00"},
		{"Credito", "20/03/2026", "Rendimento", "HGLG11 - CSHG LOGISTICA FII", "NU INVEST CORRETORA", "10", "1,10", "11,00"},
		{"Credito", "21/03/2026", "Bonificação em Ativos", "ITSA4 - ITAUSA S.A.", "XP", "5", "-", "0,00"},
	})

	req, _ := newMultipartUpload(t, "movimentacao.xlsx", xlsxBytes)
	w := httptest.NewRecorder()
	h.Preview(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Preview status = %d body=%s, want 200", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Preview missing Cache-Control: no-store")
	}

	var prevResp struct {
		Token   string        `json:"token"`
		Summary ImportSummary `json:"summary"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &prevResp); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	if len(prevResp.Token) != 64 {
		t.Fatalf("token len = %d, want 64", len(prevResp.Token))
	}
	if prevResp.Summary.NewCount != 2 || prevResp.Summary.DuplicateCount != 1 || prevResp.Summary.UnsupportedCount != 1 {
		t.Fatalf("summary inesperado: %+v", prevResp.Summary)
	}
	if prevResp.Summary.TotalsByType[EventBuy].TotalBRL != "3550.00" || prevResp.Summary.TotalsByType[EventIncome].TotalBRL != "11.00" {
		t.Fatalf("totals_by_type inesperado: %+v", prevResp.Summary.TotalsByType)
	}

	// Confirmar grava apenas os 2 novos registros e remove o token.
	confirmReq := httptest.NewRequest(http.MethodPost, "/api/movements/import/"+prevResp.Token+"/confirm", nil)
	confirmReq.SetPathValue("token", prevResp.Token)
	cw := httptest.NewRecorder()
	h.Confirm(cw, confirmReq)

	if cw.Code != http.StatusOK {
		t.Fatalf("Confirm status = %d body=%s, want 200", cw.Code, cw.Body.String())
	}
	var confirmResp struct {
		Inserted int `json:"inserted"`
	}
	if err := json.Unmarshal(cw.Body.Bytes(), &confirmResp); err != nil {
		t.Fatalf("unmarshal confirm: %v", err)
	}
	if confirmResp.Inserted != 2 {
		t.Fatalf("inserted = %d, want 2", confirmResp.Inserted)
	}

	// Segundo confirm com o mesmo token -> 404.
	cw2 := httptest.NewRecorder()
	h.Confirm(cw2, confirmReq)
	if cw2.Code != http.StatusNotFound {
		t.Fatalf("second Confirm status = %d, want 404", cw2.Code)
	}

	// Nova prévia descartada com DELETE -> 200, e posterior confirm -> 404.
	req2, _ := newMultipartUpload(t, "movimentacao.xlsx", xlsxBytes)
	w2 := httptest.NewRecorder()
	h.Preview(w2, req2)
	var prev2 struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &prev2)

	delReq := httptest.NewRequest(http.MethodDelete, "/api/movements/import/"+prev2.Token, nil)
	delReq.SetPathValue("token", prev2.Token)
	dw := httptest.NewRecorder()
	h.Discard(dw, delReq)
	if dw.Code != http.StatusOK {
		t.Fatalf("Discard status = %d body=%s, want 200", dw.Code, dw.Body.String())
	}
	dw2 := httptest.NewRecorder()
	h.Discard(dw2, delReq)
	if dw2.Code != http.StatusNotFound {
		t.Fatalf("second Discard status = %d, want 404", dw2.Code)
	}

	// Token expirado (TTL 1h) -> 404.
	req3, _ := newMultipartUpload(t, "movimentacao.xlsx", xlsxBytes)
	w3 := httptest.NewRecorder()
	h.Preview(w3, req3)
	var prev3 struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(w3.Body.Bytes(), &prev3)

	now = now.Add(time.Hour + time.Second)
	expReq := httptest.NewRequest(http.MethodPost, "/api/movements/import/"+prev3.Token+"/confirm", nil)
	expReq.SetPathValue("token", prev3.Token)
	ew := httptest.NewRecorder()
	h.Confirm(ew, expReq)
	if ew.Code != http.StatusNotFound {
		t.Fatalf("expired Confirm status = %d, want 404", ew.Code)
	}
}

func TestHTTPPreviewErrors(t *testing.T) {
	h := NewHTTPHandler(newFakeStore())

	t.Run("missing file returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/movements/import", nil)
		w := httptest.NewRecorder()
		h.Preview(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("non-xlsx extension returns 400", func(t *testing.T) {
		req, _ := newMultipartUpload(t, "movimentacao.csv", []byte("a;b\n"))
		w := httptest.NewRecorder()
		h.Preview(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("missing required columns returns 400", func(t *testing.T) {
		data := buildTestXLSX(t, []string{"Entrada/Saída", "Data"}, nil)
		req, _ := newMultipartUpload(t, "movimentacao.xlsx", data)
		w := httptest.NewRecorder()
		h.Preview(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", w.Code)
		}
	})

	t.Run("payload larger than 10 MiB returns 413", func(t *testing.T) {
		bigPayload := bytes.Repeat([]byte("a"), MaxUploadBytes+1024)
		req, _ := newMultipartUpload(t, "grande.xlsx", bigPayload)
		w := httptest.NewRecorder()
		h.Preview(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status = %d body=%s, want 413", w.Code, w.Body.String())
		}
	})
}

func TestHTTPList(t *testing.T) {
	fs := newFakeStore()
	h := NewHTTPHandler(fs)

	req := httptest.NewRequest(http.MethodGet, "/api/movements?from=2026-03-01&to=2026-03-31&type=income&asset=petr", nil)
	w := httptest.NewRecorder()
	h.List(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("List status = %d body=%s, want 200", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("List missing Cache-Control: no-store")
	}
	if fs.lastFilt.From != "2026-03-01" || fs.lastFilt.To != "2026-03-31" || fs.lastFilt.Type != "income" || fs.lastFilt.Asset != "petr" {
		t.Fatalf("filter não propagado corretamente: %+v", fs.lastFilt)
	}

	var resp ListResult
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	if resp.IncomeTotalBRL != "125.00" || len(resp.Tickers) != 2 {
		t.Fatalf("resposta inesperada: %+v", resp)
	}

	t.Run("invalid query params return 400", func(t *testing.T) {
		for _, target := range []string{
			"/api/movements?from=2026-13-01",
			"/api/movements?to=not-a-date",
			"/api/movements?from=2026-04-01&to=2026-03-01",
			"/api/movements?type=bonus",
		} {
			r := httptest.NewRequest(http.MethodGet, target, nil)
			rw := httptest.NewRecorder()
			h.List(rw, r)
			if rw.Code != http.StatusBadRequest {
				t.Fatalf("GET %s = %d, want 400", target, rw.Code)
			}
		}
	})
}

func TestHTTPPreviewMaxPendingEvictsOldest(t *testing.T) {
	h := NewHTTPHandler(newFakeStore())
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return now }

	xlsxBytes := buildTestXLSX(t, RequiredHeaders, [][]any{
		{"Credito", "10/03/2026", "Dividendo", "PETR4 - PETROBRAS", "XP", "10", "-", "10,00"},
	})

	tokens := make([]string, 0, maxPendingPreviews+2)
	for i := 0; i < maxPendingPreviews+2; i++ {
		now = now.Add(time.Second)
		req, _ := newMultipartUpload(t, "mov.xlsx", xlsxBytes)
		w := httptest.NewRecorder()
		h.Preview(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("Preview[%d] status = %d, want 200", i, w.Code)
		}
		var resp struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		tokens = append(tokens, resp.Token)
	}

	h.mu.Lock()
	count := len(h.pending)
	_, hasFirst := h.pending[tokens[0]]
	_, hasSecond := h.pending[tokens[1]]
	_, hasThird := h.pending[tokens[2]]
	_, hasLast := h.pending[tokens[len(tokens)-1]]
	h.mu.Unlock()

	if count != maxPendingPreviews {
		t.Fatalf("len(pending) = %d, want %d", count, maxPendingPreviews)
	}
	if hasFirst || hasSecond {
		t.Fatalf("expected oldest 2 tokens to be evicted")
	}
	if !hasThird || !hasLast {
		t.Fatalf("expected newest tokens to remain")
	}
}

func TestHTTPConfirmReleasesLockAndRestoresOnError(t *testing.T) {
	fs := newFakeStore()
	fs.err = fmt.Errorf("db down")
	h := NewHTTPHandler(fs)
	token := "tok-restore"
	h.pending[token] = pendingPreview{
		created: h.currentTime(),
		movements: []Movement{mustBuildMovement(t, RawRow{
			Date:           "15/03/2026",
			Direction:      "Credito",
			MovementType:   "Dividendo",
			Product:        "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
			Institution:    "XP INVESTIMENTOS CCTVM S/A",
			Quantity:       "100",
			UnitPrice:      "-",
			OperationValue: "125,00",
		})},
	}

	req := httptest.NewRequest(http.MethodPost, "/api/movements/import/"+token+"/confirm", nil)
	req.SetPathValue("token", token)
	w := httptest.NewRecorder()
	h.Confirm(w, req)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("Confirm on error status = %d, want 500", w.Code)
	}

	// Token deve ter sido restaurado após falha no InsertBatch.
	fs.err = nil
	w2 := httptest.NewRecorder()
	h.Confirm(w2, req)
	if w2.Code != http.StatusOK {
		t.Fatalf("retry Confirm status = %d body=%s, want 200", w2.Code, w2.Body.String())
	}
}
