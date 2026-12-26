package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequireManager(t *testing.T) {
	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	h := RequireManager(okHandler)

	t.Run("permite gestor", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/letters", nil)
		req = req.WithContext(WithUser(req.Context(), sampleUser(RoleManager)))
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		assertNoStore(t, w)
	})

	t.Run("bloqueia proprietario com 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/letters", nil)
		req = req.WithContext(WithUser(req.Context(), sampleUser(RoleOwner)))
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		if w.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusForbidden)
		}
		assertNoStore(t, w)
	})

	t.Run("retorna 401 sem usuario no contexto", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/letters", nil)
		w := httptest.NewRecorder()

		h.ServeHTTP(w, req)

		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
		}
		assertNoStore(t, w)
	})
}
