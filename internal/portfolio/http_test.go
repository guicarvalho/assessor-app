package portfolio

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRejectInvalidDate(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/portfolio?date=bad", nil)
	w := httptest.NewRecorder()
	Handler(nil).ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("HTTP %d", w.Code)
	}
}
