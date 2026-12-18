package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"assessor/internal/exchange"
	"assessor/internal/pdfimport"
)

func TestUploadRejectsMissingFile(t *testing.T) {
	s := imports{pending: map[string]preview{}}
	req := httptest.NewRequest("POST", "/api/import", strings.NewReader(""))
	w := httptest.NewRecorder()
	s.upload(w, req)
	if w.Code != 400 {
		t.Fatalf("status = %d", w.Code)
	}
}

func TestExpiredPreviewIsRejected(t *testing.T) {
	s := imports{pending: map[string]preview{"old": {created: time.Now().Add(-2 * time.Hour)}}}
	req := httptest.NewRequest("DELETE", "/api/import/old", nil)
	req.SetPathValue("token", "old")
	w := httptest.NewRecorder()
	s.action(w, req)
	if w.Code != 404 || len(s.pending) != 0 {
		t.Fatalf("status %d, pending %d", w.Code, len(s.pending))
	}
}

func TestPreviewKeepsAllFields(t *testing.T) {
	headers := []string{"data_base", "ativo_id", "classe", "emissor", "quantidade"}
	values := []string{"2026-01-01", "ACAO1", "ações", "Emissor", "1,5"}
	got := previewFields(headers, values)
	for i, key := range headers {
		if got[key] != values[i] {
			t.Fatalf("%s = %q", key, got[key])
		}
	}
}

func TestMissingRateIsUnavailableWithoutError(t *testing.T) {
	if !rateUnavailable(exchange.Rate{}, nil) {
		t.Fatal("cotação ausente deve gerar aviso")
	}
}
func TestCancelUnknownPreview(t *testing.T) {
	s := imports{pending: map[string]preview{}}
	req := httptest.NewRequest("DELETE", "/api/import/absent", nil)
	req.SetPathValue("token", "absent")
	w := httptest.NewRecorder()
	s.action(w, req)
	if w.Code != 404 {
		t.Fatalf("status = %d", w.Code)
	}
}

func newUploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("arquivo", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestUploadCSVKeepsFlowWithoutCallingPDFExtractor(t *testing.T) {
	called := false
	s := imports{
		pending: map[string]preview{},
		extractPDF: func(context.Context, string, []byte) ([][]string, error) {
			called = true
			return nil, errors.New("unexpected pdf call")
		},
	}

	t.Run("valid csv", func(t *testing.T) {
		called = false
		csvContent := "data_base;instituicao;conta;ativo_id;ativo;classe;moeda;valor_mercado\n2026-01-15;XP;C1;PETR4;Petrobras;ações;BRL;1000,00\n"
		w := httptest.NewRecorder()
		s.upload(w, newUploadRequest(t, "carteira.csv", []byte(csvContent)))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
		if called {
			t.Fatal("extractPDF must not be called for .csv")
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["token"] == "" {
			t.Fatalf("expected non-empty token, got %v", resp)
		}
	})

	t.Run("invalid csv", func(t *testing.T) {
		called = false
		csvContent := "data_base;instituicao\n2026-01-15;XP\n"
		w := httptest.NewRecorder()
		s.upload(w, newUploadRequest(t, "carteira.csv", []byte(csvContent)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
		}
		if called {
			t.Fatal("extractPDF must not be called for invalid .csv")
		}
		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["error"] == "" {
			t.Fatalf("expected error message, got %v", resp)
		}
	})
}

func TestUploadValidPDFReturnsPreview(t *testing.T) {
	var gotName string
	var gotBytes []byte
	s := imports{
		pending: map[string]preview{},
		extractPDF: func(_ context.Context, filename string, pdfData []byte) ([][]string, error) {
			gotName = filename
			gotBytes = pdfData
			return [][]string{
				{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado", "emissor", "pais", "quantidade", "preco_medio"},
				{"2026-01-15", "BTG", "001", "ITUB4", "Itau", "ações", "BRL", "2500,50", "", "BR", "100", "25,00"},
			}, nil
		},
	}

	pdfPayload := []byte("%PDF-1.4\nfake-pdf-content")
	w := httptest.NewRecorder()
	s.upload(w, newUploadRequest(t, "extrato.PDF", pdfPayload))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if gotName != "extrato.PDF" || !bytes.Equal(gotBytes, pdfPayload) {
		t.Fatalf("extractor received (%q, %q)", gotName, string(gotBytes))
	}

	var resp struct {
		Token       string              `json:"token"`
		Rows        []map[string]string `json:"rows"`
		Warnings    []string            `json:"warnings"`
		Errors      []string            `json:"errors"`
		Rates       []any               `json:"rates"`
		Totals      map[string]any      `json:"totals"`
		Replacement bool                `json:"replacement"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Token == "" {
		t.Fatal("expected non-empty token")
	}
	if len(resp.Rows) != 1 || resp.Rows[0]["ativo_id"] != "ITUB4" {
		t.Fatalf("unexpected rows: %+v", resp.Rows)
	}
	if len(resp.Errors) != 0 {
		t.Fatalf("expected no errors, got %v", resp.Errors)
	}
	if len(resp.Rates) != 1 || len(resp.Totals) != 1 || resp.Replacement {
		t.Fatalf("unexpected preview metadata: rates=%v totals=%v replacement=%v", resp.Rates, resp.Totals, resp.Replacement)
	}
	if len(s.pending) != 1 {
		t.Fatalf("expected 1 pending preview, got %d", len(s.pending))
	}
}

func TestUploadRejectsUnsupportedExtension(t *testing.T) {
	called := false
	s := imports{
		pending: map[string]preview{},
		extractPDF: func(context.Context, string, []byte) ([][]string, error) {
			called = true
			return nil, nil
		},
	}

	for _, name := range []string{"carteira.xlsx", "carteira.txt", "semextensao"} {
		w := httptest.NewRecorder()
		s.upload(w, newUploadRequest(t, name, []byte("conteudo")))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, body = %s", name, w.Code, w.Body.String())
		}
		if called {
			t.Fatalf("%s: extractPDF should not be called", name)
		}
		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["error"] == "" {
			t.Fatalf("%s: expected error message", name)
		}
	}
}

func TestUploadPDFErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "missing config", err: fmt.Errorf("cfg: %w", pdfimport.ErrMissingConfig), wantStatus: http.StatusServiceUnavailable},
		{name: "upstream", err: fmt.Errorf("net: %w", pdfimport.ErrUpstream), wantStatus: http.StatusBadGateway},
		{name: "unreadable", err: fmt.Errorf("empty: %w", pdfimport.ErrUnreadablePDF), wantStatus: http.StatusUnprocessableEntity},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := imports{
				pending: map[string]preview{},
				extractPDF: func(context.Context, string, []byte) ([][]string, error) {
					return nil, tc.err
				},
			}
			w := httptest.NewRecorder()
			s.upload(w, newUploadRequest(t, "carteira.pdf", []byte("%PDF-1.4")))
			if w.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", w.Code, tc.wantStatus, w.Body.String())
			}
			var resp map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if resp["error"] == "" {
				t.Fatalf("expected error message, got %v", resp)
			}
			if len(s.pending) != 0 {
				t.Fatalf("expected empty pending map, got %d", len(s.pending))
			}
		})
	}
}

func TestUploadPDFValidationFailureReturns200WithErrorsWithoutPending(t *testing.T) {
	s := imports{
		pending: map[string]preview{},
		extractPDF: func(context.Context, string, []byte) ([][]string, error) {
			return [][]string{
				{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado", "emissor", "pais", "quantidade", "preco_medio"},
				{"2026-01-15", "BTG", "001", "ITUB4", "Itau", "Ações", "BRL", "2500,50", "", "BR", "100", "25,00"},
				{"2026-01-15", "BTG", "001", "VALE3", "Vale", "ações", "BRL", "valor-invalido", "", "BR", "10", "50,00"},
			}, nil
		},
	}

	w := httptest.NewRecorder()
	s.upload(w, newUploadRequest(t, "carteira.pdf", []byte("%PDF-1.4")))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	if len(s.pending) != 0 {
		t.Fatalf("expected no pending preview saved, got %d", len(s.pending))
	}

	var resp struct {
		Token       string              `json:"token"`
		Rows        []map[string]string `json:"rows"`
		Warnings    []string            `json:"warnings"`
		Errors      []string            `json:"errors"`
		Totals      map[string]any      `json:"totals"`
		Replacement bool                `json:"replacement"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Token != "" {
		t.Fatalf("expected empty token, got %q", resp.Token)
	}
	if resp.Replacement {
		t.Fatal("expected replacement=false")
	}
	if len(resp.Warnings) != 0 {
		t.Fatalf("expected empty warnings, got %v", resp.Warnings)
	}
	if len(resp.Totals) != 0 {
		t.Fatalf("expected empty totals, got %v", resp.Totals)
	}
	if len(resp.Errors) != 1 || resp.Errors[0] == "" {
		t.Fatalf("expected 1 validation error, got %v", resp.Errors)
	}
	if len(resp.Rows) != 2 {
		t.Fatalf("expected 2 original rows, got %d", len(resp.Rows))
	}
	if resp.Rows[0]["classe"] != "Ações" || resp.Rows[1]["valor_mercado"] != "valor-invalido" {
		t.Fatalf("expected untouched original rows, got %+v", resp.Rows)
	}
}
