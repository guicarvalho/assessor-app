package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"assessor/internal/exchange"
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
