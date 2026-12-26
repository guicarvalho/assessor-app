package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"assessor/internal/auth"
	"assessor/internal/exchange"
	"assessor/internal/letters"
	"assessor/internal/movements"
	"assessor/internal/portfolio"
	"assessor/internal/recommendations"
)

type stubAuthStore struct {
	sessions        map[string]auth.User
	users           []auth.User
	getSessionCalls int
	listUsersCalls  int
}

func (s *stubAuthStore) Authenticate(context.Context, string, string) (auth.User, error) {
	return auth.User{}, auth.ErrInvalidCredentials
}
func (s *stubAuthStore) CreateSession(context.Context, string) (string, time.Time, error) {
	return "new-tok", time.Now().UTC().Add(auth.SessionTTL), nil
}
func (s *stubAuthStore) GetSessionUser(_ context.Context, rawToken string) (auth.User, error) {
	s.getSessionCalls++
	if u, ok := s.sessions[rawToken]; ok {
		return u, nil
	}
	return auth.User{}, auth.ErrUnauthorized
}
func (s *stubAuthStore) DeleteSession(context.Context, string) error { return nil }
func (s *stubAuthStore) ListUsers(context.Context) ([]auth.User, error) {
	s.listUsersCalls++
	if s.users == nil {
		return []auth.User{}, nil
	}
	out := make([]auth.User, len(s.users))
	copy(out, s.users)
	return out, nil
}
func (s *stubAuthStore) CreateUser(context.Context, string, string, string, string) (auth.User, error) {
	return auth.User{}, auth.ErrInvalidInput
}
func (s *stubAuthStore) UpdateUser(context.Context, string, *string, *bool) (auth.User, error) {
	return auth.User{}, auth.ErrNotFound
}
func (s *stubAuthStore) ResetPassword(context.Context, string, string) error { return auth.ErrNotFound }
func (s *stubAuthStore) DeleteUser(context.Context, string) error            { return auth.ErrNotFound }

type stubRecommendationsStore struct {
	listCalls int
}

func (s *stubRecommendationsStore) List(context.Context, string) ([]recommendations.Recommendation, error) {
	s.listCalls++
	return []recommendations.Recommendation{}, nil
}
func (s *stubRecommendationsStore) Create(_ context.Context, in recommendations.CreateInput, _, authorName string) (recommendations.Recommendation, error) {
	return recommendations.Recommendation{
		ID:              "rec-1",
		RecommendedDate: in.RecommendedDate,
		Notes:           in.Notes,
		Status:          recommendations.StatusPending,
		CreatedByName:   authorName,
		Items:           []recommendations.Item{},
	}, nil
}
func (s *stubRecommendationsStore) UpdateStatus(_ context.Context, id, status string) (recommendations.Recommendation, error) {
	return recommendations.Recommendation{ID: id, Status: status, Items: []recommendations.Item{}}, nil
}
func (s *stubRecommendationsStore) Delete(context.Context, string) error { return nil }

type stubMovementsStore struct {
	listCalls int
}

func (s *stubMovementsStore) FindExistingHashes(context.Context, []string) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (s *stubMovementsStore) InsertBatch(context.Context, []movements.Movement) (int, error) {
	return 0, nil
}
func (s *stubMovementsStore) List(context.Context, movements.ListFilter) (movements.ListResult, error) {
	s.listCalls++
	return movements.ListResult{
		Movements:      []movements.Movement{},
		IncomeTotalBRL: "0.00",
		Tickers:        []string{},
	}, nil
}

type stubLettersStore struct{}

func (s *stubLettersStore) List(context.Context, letters.ListFilter) (letters.ListResult, error) {
	return letters.ListResult{
		Letters:        []letters.LetterSummary{},
		AvailableYears: []int{},
	}, nil
}
func (s *stubLettersStore) GetByID(_ context.Context, id string, _ bool) (letters.LetterDetail, error) {
	return letters.LetterDetail{
		LetterSummary: letters.LetterSummary{ID: id, Competence: "2026-12", Title: "Carta", Status: letters.StatusPublished, AuthorName: "Gestor"},
	}, nil
}
func (s *stubLettersStore) GetByCompetence(_ context.Context, comp string) (*letters.CompetenceLetter, error) {
	return &letters.CompetenceLetter{ID: "l-1", Competence: comp, Title: "Carta"}, nil
}
func (s *stubLettersStore) MarkOwnerRead(_ context.Context, id string) (letters.LetterDetail, error) {
	now := time.Now().UTC()
	return letters.LetterDetail{
		LetterSummary: letters.LetterSummary{ID: id, Competence: "2026-12", Title: "Carta", Status: letters.StatusPublished, AuthorName: "Gestor", OwnerReadAt: &now},
	}, nil
}
func (s *stubLettersStore) Create(_ context.Context, in letters.SaveInput, _, authorName string) (letters.LetterDetail, error) {
	return letters.LetterDetail{
		LetterSummary: letters.LetterSummary{ID: "l-new", Competence: in.Competence, Title: in.Title, Status: letters.StatusDraft, AuthorName: authorName},
	}, nil
}
func (s *stubLettersStore) Update(_ context.Context, id string, in letters.SaveInput) (letters.LetterDetail, error) {
	return letters.LetterDetail{
		LetterSummary: letters.LetterSummary{ID: id, Competence: in.Competence, Title: in.Title, Status: in.Status, AuthorName: "Gestor"},
	}, nil
}
func (s *stubLettersStore) Delete(context.Context, string) (string, error) { return "", nil }
func (s *stubLettersStore) UpsertPDFMeta(_ context.Context, _, filename, _ string, sizeBytes int) (letters.LetterPDF, string, error) {
	return letters.LetterPDF{Filename: filename, SizeBytes: sizeBytes, UploadedAt: time.Now().UTC()}, "", nil
}
func (s *stubLettersStore) GetPDFMeta(_ context.Context, letterID string, includeDrafts bool) (letters.LetterPDFMeta, error) {
	if letterID == "l-draft" && !includeDrafts {
		return letters.LetterPDFMeta{}, letters.ErrNotFound
	}
	return letters.LetterPDFMeta{Filename: "carta.pdf", ContentType: letters.PDFContentType, SizeBytes: 8, ObjectKey: "letters/" + letterID + "/obj.pdf"}, nil
}
func (s *stubLettersStore) DeletePDFMeta(context.Context, string) (string, error) { return "", nil }

type stubLettersObjectStore struct {
	presignCalls int
}

func (s *stubLettersObjectStore) Put(context.Context, string, []byte) error { return nil }
func (s *stubLettersObjectStore) Get(context.Context, string) ([]byte, error) {
	return []byte("%PDF-1.4"), nil
}
func (s *stubLettersObjectStore) Delete(context.Context, string) error { return nil }
func (s *stubLettersObjectStore) PresignGet(_ context.Context, key, filename string, ttl time.Duration) (string, error) {
	s.presignCalls++
	return "http://127.0.0.1:9000/assessor-letters/" + key + "?filename=" + filename + "&ttl=" + ttl.String(), nil
}

type stubLettersExtractor struct{}

func (s *stubLettersExtractor) Extract(context.Context, string, []byte) (letters.ExtractedLetter, error) {
	return letters.ExtractedLetter{Title: "Extraída", ExecutiveSummary: "<p>Resumo</p>"}, nil
}

func makeStubWebDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"index.html":                   "<html>index</html>",
		"positions.html":               "<html>positions</html>",
		"recommendations.html":         "<html>recommendations</html>",
		"income.html":                  "<html>income</html>",
		"income.js":                    "console.log(1)",
		"movements.html":               "<html>movements</html>",
		"letters.html":                 "<html>letters</html>",
		"login.html":                   "<html>login</html>",
		"users.html":                   "<html>users</html>",
		"app.js":                       "console.log('app')",
		"recommendations.js":           "console.log('recommendations')",
		"movements.js":                 "console.log('movements')",
		"letters.js":                   "console.log('letters')",
		"login.js":                     "console.log('login')",
		"password-toggle.js":           "console.log('toggle')",
		"users.js":                     "console.log('users')",
		"tokens.css":                   ":root{}",
		"style.css":                    "body{}",
		"mobile.css":                   "/* mobile */",
		"sidebar.js":                   "",
		"lucide-0.468.0-subset.min.js": "window.lucide = {};",
		"carteira.csv":                 "data_base;ativo\n",
		"logo-dark.svg":                "<svg/>",
		"logo-light.svg":               "<svg/>",
		"icon.svg":                     "<svg/>",
		"apple-touch-icon.png":         "png",
		"icon-192.png":                 "png",
		"icon-512.png":                 "png",
		"manifest.webmanifest":         "{}",
		"sw.js":                        "// sw",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAccessMatrix(t *testing.T) {
	store := &stubAuthStore{
		sessions: map[string]auth.User{
			"owner-tok":   {ID: "1", Name: "Owner", Email: "o@ex.com", Role: auth.RoleOwner, Active: true},
			"manager-tok": {ID: "2", Name: "Manager", Email: "m@ex.com", Role: auth.RoleManager, Active: true},
		},
	}
	imp := &imports{pending: map[string]preview{}}
	recStore := &stubRecommendationsStore{}
	movStore := &stubMovementsStore{}
	lettersStore := &stubLettersStore{}
	lettersObjectStore := &stubLettersObjectStore{}
	lettersExtractor := &stubLettersExtractor{}
	portfolioCache := portfolio.NewCachedService(nil, exchange.NewCachedClient(exchange.Client{}, exchange.DefaultCacheTTL, nil), exchange.DefaultCacheTTL, nil)
	handler := newMux(nil, store, recStore, movStore, lettersStore, lettersObjectStore, lettersExtractor, portfolioCache, imp, makeStubWebDir(t))

	doReq := func(method, target, token, body string) *httptest.ResponseRecorder {
		var rBody *strings.Reader
		if body != "" {
			rBody = strings.NewReader(body)
		} else {
			rBody = strings.NewReader("")
		}
		req := httptest.NewRequest(method, target, rBody)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: token})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	t.Run("mcp allowed without auth", func(t *testing.T) {
		w := doReq(http.MethodPost, "/mcp", "", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		if w.Code == http.StatusUnauthorized || w.Code == http.StatusForbidden || w.Code == http.StatusFound || w.Code == http.StatusNotFound {
			t.Fatalf("POST /mcp unexpected status=%d body=%s", w.Code, w.Body.String())
		}
	})

	t.Run("public pages and assets allowed without auth", func(t *testing.T) {
		publicGETs := []string{
			"/login",
			"/tokens.css",
			"/style.css",
			"/mobile.css",
			"/password-toggle.js",
			"/lucide-0.468.0-subset.min.js",
			"/login.js",
			"/logo-dark.svg",
			"/logo-light.svg",
			"/icon.svg",
			"/apple-touch-icon.png",
			"/icon-192.png",
			"/icon-512.png",
			"/manifest.webmanifest",
			"/sw.js",
		}
		for _, path := range publicGETs {
			w := doReq(http.MethodGet, path, "", "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", path, w.Code)
			}
		}
		wLogout := doReq(http.MethodPost, "/api/auth/logout", "", "")
		if wLogout.Code != http.StatusOK {
			t.Fatalf("POST /api/auth/logout = %d, want 200", wLogout.Code)
		}
		wLogin := doReq(http.MethodPost, "/api/auth/login", "", `{"email":"x@y.com","password":"bad"}`)
		if wLogin.Code != http.StatusUnauthorized {
			t.Fatalf("POST /api/auth/login = %d, want 401", wLogin.Code)
		}
	})

	t.Run("cross-origin login and logout blocked with 403", func(t *testing.T) {
		for _, path := range []string{"/api/auth/login", "/api/auth/logout"} {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"email":"x@y.com","password":"bad"}`))
			req.Host = "assessor.local"
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", "https://evil.example")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("cross-origin POST %s = %d, want 403", path, w.Code)
			}
		}
		recMutations := []struct{ method, path, body string }{
			{http.MethodPost, "/api/recommendations", `{"recommended_date":"2026-12-19","items":[{"operation":"sell","asset_class":"FIIs","asset":"XPLG11","target_type":"total"}]}`},
			{http.MethodPatch, "/api/recommendations/rec-1", `{"status":"executed"}`},
			{http.MethodDelete, "/api/recommendations/rec-1", ""},
		}
		for _, tc := range recMutations {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Host = "assessor.local"
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set("Origin", "https://evil.example")
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "manager-tok"})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("cross-origin %s %s = %d, want 403", tc.method, tc.path, w.Code)
			}
		}
		movMutations := []struct{ method, path string }{
			{http.MethodPost, "/api/movements/import"},
			{http.MethodPost, "/api/movements/import/tok/confirm"},
			{http.MethodDelete, "/api/movements/import/tok"},
		}
		for _, tc := range movMutations {
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Host = "assessor.local"
			req.Header.Set("Origin", "https://evil.example")
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "owner-tok"})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("cross-origin %s %s = %d, want 403", tc.method, tc.path, w.Code)
			}
		}
		letterMutations := []struct{ method, path, body string }{
			{http.MethodPost, "/api/letters", `{"competence":"2026-12","title":"Carta","status":"draft"}`},
			{http.MethodPut, "/api/letters/l-1", `{"competence":"2026-12","title":"Carta","status":"draft"}`},
			{http.MethodDelete, "/api/letters/l-1", ""},
			{http.MethodPut, "/api/letters/l-1/pdf", ""},
			{http.MethodDelete, "/api/letters/l-1/pdf", ""},
			{http.MethodPost, "/api/letters/extract-pdf", ""},
			{http.MethodPost, "/api/letters/l-1/extract-pdf", ""},
		}
		for _, tc := range letterMutations {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Host = "assessor.local"
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			req.Header.Set("Origin", "https://evil.example")
			req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "manager-tok"})
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("cross-origin %s %s = %d, want 403", tc.method, tc.path, w.Code)
			}
		}
	})

	t.Run("unauthenticated protected routes redirect or return 401", func(t *testing.T) {
		redirects := []string{"/", "/index.html", "/positions", "/positions.html", "/recommendations", "/recommendations.html", "/movements", "/movements.html", "/income", "/income.html", "/letters", "/letters.html", "/users", "/users.html", "/carteira.csv"}
		for _, path := range redirects {
			w := doReq(http.MethodGet, path, "", "")
			if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
				t.Fatalf("GET %s unauth = %d loc=%q, want 302 /login", path, w.Code, w.Header().Get("Location"))
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s missing Cache-Control: no-store", path)
			}
		}
		unauthorized := []struct{ method, path string }{
			{http.MethodGet, "/app.js"},
			{http.MethodGet, "/recommendations.js"},
			{http.MethodGet, "/movements.js"},
			{http.MethodGet, "/income.js"},
			{http.MethodGet, "/letters.js"},
			{http.MethodGet, "/users.js"},
			{http.MethodGet, "/api/auth/me"},
			{http.MethodGet, "/api/portfolio"},
			{http.MethodGet, "/api/portfolio/history"},
			{http.MethodGet, "/api/dates"},
			{http.MethodGet, "/api/recommendations"},
			{http.MethodPost, "/api/recommendations"},
			{http.MethodPatch, "/api/recommendations/1"},
			{http.MethodDelete, "/api/recommendations/1"},
			{http.MethodGet, "/api/movements"},
			{http.MethodPost, "/api/movements/import"},
			{http.MethodPost, "/api/movements/import/tok/confirm"},
			{http.MethodDelete, "/api/movements/import/tok"},
			{http.MethodPost, "/api/import"},
			{http.MethodPost, "/api/import/tok/confirm"},
			{http.MethodDelete, "/api/import/tok"},
			{http.MethodGet, "/api/users"},
			{http.MethodPost, "/api/users"},
			{http.MethodPatch, "/api/users/1"},
			{http.MethodPost, "/api/users/1/password"},
			{http.MethodDelete, "/api/users/1"},
			{http.MethodGet, "/api/letters"},
			{http.MethodGet, "/api/letters/by-competence/2026-12"},
			{http.MethodGet, "/api/letters/l-1"},
			{http.MethodGet, "/api/letters/l-1/pdf"},
			{http.MethodPost, "/api/letters"},
			{http.MethodPut, "/api/letters/l-1"},
			{http.MethodDelete, "/api/letters/l-1"},
			{http.MethodPut, "/api/letters/l-1/pdf"},
			{http.MethodDelete, "/api/letters/l-1/pdf"},
			{http.MethodPost, "/api/letters/extract-pdf"},
			{http.MethodPost, "/api/letters/l-1/extract-pdf"},
		}
		for _, tc := range unauthorized {
			w := doReq(tc.method, tc.path, "", "")
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("%s %s unauth = %d, want 401", tc.method, tc.path, w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("%s %s missing Cache-Control: no-store", tc.method, tc.path)
			}
		}
	})

	t.Run("manager allowed on read and recommendations routes and denied 403 on owner routes", func(t *testing.T) {
		allowed := []string{"/", "/index.html", "/positions", "/positions.html", "/recommendations", "/recommendations.html", "/movements", "/movements.html", "/income", "/income.html", "/letters", "/letters.html", "/app.js", "/recommendations.js", "/movements.js", "/income.js", "/letters.js", "/api/auth/me", "/api/recommendations", "/api/movements", "/api/letters", "/api/letters/by-competence/2026-12", "/api/letters/l-1"}
		for _, path := range allowed {
			w := doReq(http.MethodGet, path, "manager-tok", "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s as manager = %d, want 200", path, w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s as manager missing Cache-Control: no-store", path)
			}
		}
		for _, path := range []string{"/api/letters/l-1/pdf", "/api/letters/l-draft/pdf"} {
			wPDF := doReq(http.MethodGet, path, "manager-tok", "")
			if wPDF.Code != http.StatusFound || wPDF.Header().Get("Location") == "" || wPDF.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s as manager = %d loc=%q cc=%q, want 302 with Location and no-store", path, wPDF.Code, wPDF.Header().Get("Location"), wPDF.Header().Get("Cache-Control"))
			}
		}
		wCreate := doReq(http.MethodPost, "/api/recommendations", "manager-tok", `{"recommended_date":"2026-12-19","items":[{"operation":"sell","asset_class":"FIIs","asset":"XPLG11","target_type":"total"}]}`)
		if wCreate.Code != http.StatusCreated || wCreate.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/recommendations as manager = %d cc=%q, want 201 no-store", wCreate.Code, wCreate.Header().Get("Cache-Control"))
		}
		wPatch := doReq(http.MethodPatch, "/api/recommendations/rec-1", "manager-tok", `{"status":"executed"}`)
		if wPatch.Code != http.StatusOK || wPatch.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("PATCH /api/recommendations/rec-1 as manager = %d cc=%q, want 200 no-store", wPatch.Code, wPatch.Header().Get("Cache-Control"))
		}
		wDel := doReq(http.MethodDelete, "/api/recommendations/rec-1", "manager-tok", "")
		if wDel.Code != http.StatusNoContent || wDel.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("DELETE /api/recommendations/rec-1 as manager = %d cc=%q, want 204 no-store", wDel.Code, wDel.Header().Get("Cache-Control"))
		}
		wLetterCreate := doReq(http.MethodPost, "/api/letters", "manager-tok", `{"competence":"2026-12","title":"Carta","status":"draft"}`)
		if wLetterCreate.Code != http.StatusCreated || wLetterCreate.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/letters as manager = %d cc=%q, want 201 no-store", wLetterCreate.Code, wLetterCreate.Header().Get("Cache-Control"))
		}
		wLetterPut := doReq(http.MethodPut, "/api/letters/l-1", "manager-tok", `{"competence":"2026-12","title":"Carta","status":"draft"}`)
		if wLetterPut.Code != http.StatusOK || wLetterPut.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("PUT /api/letters/l-1 as manager = %d cc=%q, want 200 no-store", wLetterPut.Code, wLetterPut.Header().Get("Cache-Control"))
		}
		wLetterDel := doReq(http.MethodDelete, "/api/letters/l-1", "manager-tok", "")
		if wLetterDel.Code != http.StatusNoContent || wLetterDel.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("DELETE /api/letters/l-1 as manager = %d cc=%q, want 204 no-store", wLetterDel.Code, wLetterDel.Header().Get("Cache-Control"))
		}
		wLetterDelPDF := doReq(http.MethodDelete, "/api/letters/l-1/pdf", "manager-tok", "")
		if wLetterDelPDF.Code != http.StatusNoContent || wLetterDelPDF.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("DELETE /api/letters/l-1/pdf as manager = %d cc=%q, want 204 no-store", wLetterDelPDF.Code, wLetterDelPDF.Header().Get("Cache-Control"))
		}
		wLetterExtractByID := doReq(http.MethodPost, "/api/letters/l-1/extract-pdf", "manager-tok", "")
		if wLetterExtractByID.Code != http.StatusOK || wLetterExtractByID.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/letters/l-1/extract-pdf as manager = %d cc=%q, want 200 no-store", wLetterExtractByID.Code, wLetterExtractByID.Header().Get("Cache-Control"))
		}
		forbidden := []struct{ method, path string }{
			{http.MethodGet, "/carteira.csv"},
			{http.MethodPost, "/api/import"},
			{http.MethodPost, "/api/import/tok/confirm"},
			{http.MethodDelete, "/api/import/tok"},
			{http.MethodPost, "/api/movements/import"},
			{http.MethodPost, "/api/movements/import/tok/confirm"},
			{http.MethodDelete, "/api/movements/import/tok"},
			{http.MethodGet, "/users"},
			{http.MethodGet, "/users.html"},
			{http.MethodGet, "/users.js"},
			{http.MethodGet, "/api/users"},
			{http.MethodPost, "/api/users"},
			{http.MethodPatch, "/api/users/1"},
			{http.MethodPost, "/api/users/1/password"},
			{http.MethodDelete, "/api/users/1"},
		}
		for _, tc := range forbidden {
			w := doReq(tc.method, tc.path, "manager-tok", "")
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s %s as manager = %d, want 403", tc.method, tc.path, w.Code)
			}
		}
	})

	t.Run("owner allowed on owner and recommendations routes", func(t *testing.T) {
		allowed := []string{"/", "/index.html", "/positions", "/positions.html", "/recommendations", "/recommendations.html", "/movements", "/movements.html", "/income", "/income.html", "/letters", "/letters.html", "/app.js", "/recommendations.js", "/movements.js", "/income.js", "/letters.js", "/carteira.csv", "/users", "/users.html", "/users.js", "/api/auth/me", "/api/recommendations", "/api/movements", "/api/letters", "/api/letters/by-competence/2026-12", "/api/letters/l-1", "/api/users"}
		for _, path := range allowed {
			w := doReq(http.MethodGet, path, "owner-tok", "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s as owner = %d, want 200", path, w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s as owner missing Cache-Control: no-store", path)
			}
		}
		wPubPDF := doReq(http.MethodGet, "/api/letters/l-1/pdf", "owner-tok", "")
		if wPubPDF.Code != http.StatusFound || wPubPDF.Header().Get("Location") == "" || wPubPDF.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("GET /api/letters/l-1/pdf as owner = %d loc=%q cc=%q, want 302 with Location and no-store", wPubPDF.Code, wPubPDF.Header().Get("Location"), wPubPDF.Header().Get("Cache-Control"))
		}
		presignBefore := lettersObjectStore.presignCalls
		wDraftPDF := doReq(http.MethodGet, "/api/letters/l-draft/pdf", "owner-tok", "")
		if wDraftPDF.Code != http.StatusNotFound || lettersObjectStore.presignCalls != presignBefore {
			t.Fatalf("GET /api/letters/l-draft/pdf as owner = %d presignCalls=%d (before=%d), want 404 without presign", wDraftPDF.Code, lettersObjectStore.presignCalls, presignBefore)
		}
		wCreate := doReq(http.MethodPost, "/api/recommendations", "owner-tok", `{"recommended_date":"2026-12-19","items":[{"operation":"buy","asset_class":"FIIs","asset":"IMBB11","target_type":"amount","amount_brl":"18500.00"}]}`)
		if wCreate.Code != http.StatusCreated || wCreate.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/recommendations as owner = %d cc=%q, want 201 no-store", wCreate.Code, wCreate.Header().Get("Cache-Control"))
		}
		wPatch := doReq(http.MethodPatch, "/api/recommendations/rec-1", "owner-tok", `{"status":"discarded"}`)
		if wPatch.Code != http.StatusOK || wPatch.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("PATCH /api/recommendations/rec-1 as owner = %d cc=%q, want 200 no-store", wPatch.Code, wPatch.Header().Get("Cache-Control"))
		}
		wDel := doReq(http.MethodDelete, "/api/recommendations/rec-1", "owner-tok", "")
		if wDel.Code != http.StatusNoContent || wDel.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("DELETE /api/recommendations/rec-1 as owner = %d cc=%q, want 204 no-store", wDel.Code, wDel.Header().Get("Cache-Control"))
		}
		wMovImp := doReq(http.MethodPost, "/api/movements/import", "owner-tok", "")
		if wMovImp.Code != http.StatusBadRequest || wMovImp.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/movements/import as owner = %d cc=%q, want 400 no-store", wMovImp.Code, wMovImp.Header().Get("Cache-Control"))
		}
		wMovConf := doReq(http.MethodPost, "/api/movements/import/missing/confirm", "owner-tok", "")
		if wMovConf.Code != http.StatusNotFound || wMovConf.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("POST /api/movements/import/missing/confirm as owner = %d cc=%q, want 404 no-store", wMovConf.Code, wMovConf.Header().Get("Cache-Control"))
		}
		wMovDel := doReq(http.MethodDelete, "/api/movements/import/missing", "owner-tok", "")
		if wMovDel.Code != http.StatusNotFound || wMovDel.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("DELETE /api/movements/import/missing as owner = %d cc=%q, want 404 no-store", wMovDel.Code, wMovDel.Header().Get("Cache-Control"))
		}
		forbiddenLetters := []struct{ method, path, body string }{
			{http.MethodPost, "/api/letters", `{"competence":"2026-12","title":"Carta","status":"draft"}`},
			{http.MethodPut, "/api/letters/l-1", `{"competence":"2026-12","title":"Carta","status":"draft"}`},
			{http.MethodDelete, "/api/letters/l-1", ""},
			{http.MethodPut, "/api/letters/l-1/pdf", ""},
			{http.MethodDelete, "/api/letters/l-1/pdf", ""},
			{http.MethodPost, "/api/letters/extract-pdf", ""},
			{http.MethodPost, "/api/letters/l-1/extract-pdf", ""},
		}
		for _, tc := range forbiddenLetters {
			w := doReq(tc.method, tc.path, "owner-tok", tc.body)
			if w.Code != http.StatusForbidden {
				t.Fatalf("%s %s as owner = %d, want 403", tc.method, tc.path, w.Code)
			}
		}
	})

	t.Run("legacy import routes return 404", func(t *testing.T) {
		for _, path := range []string{"/import", "/import.html"} {
			for _, tok := range []string{"", "manager-tok", "owner-tok"} {
				w := doReq(http.MethodGet, path, tok, "")
				if w.Code != http.StatusNotFound {
					t.Fatalf("GET %s tok=%q = %d, want 404", path, tok, w.Code)
				}
			}
		}
	})
}

func TestStaticWebAssets(t *testing.T) {
	webDir := filepath.Join("..", "..", "web")
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(webDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(b)
	}

	t.Run("legacy web/import.html removed", func(t *testing.T) {
		if _, err := os.Stat(filepath.Join(webDir, "import.html")); !os.IsNotExist(err) {
			t.Fatalf("web/import.html must not exist (err=%v)", err)
		}
	})

	t.Run("login.html does not load app.js and exposes form hooks", func(t *testing.T) {
		html := read("login.html")
		if strings.Contains(html, "app.js") {
			t.Fatalf("web/login.html must not load app.js")
		}
		for _, hook := range []string{`id="login-form"`, `id="email"`, `id="password"`, `id="login-error"`, `src="/login.js"`} {
			if !strings.Contains(html, hook) {
				t.Fatalf("web/login.html missing %s", hook)
			}
		}
	})

	t.Run("index.html and positions.html expose role/logout/users hooks hidden by default", func(t *testing.T) {
		for _, name := range []string{"index.html", "positions.html"} {
			html := read(name)
			for _, hook := range []string{`id="nav-users"`, `id="user-role"`, `id="logout-btn"`} {
				if !strings.Contains(html, hook) {
					t.Fatalf("web/%s missing %s", name, hook)
				}
			}
			if !strings.Contains(html, `id="nav-users"`) || !strings.Contains(html, `href="/users" hidden`) {
				t.Fatalf("web/%s must keep #nav-users hidden by default", name)
			}
		}
		pos := read("positions.html")
		if !strings.Contains(pos, `id="open-import" hidden`) {
			t.Fatalf("web/positions.html must keep #open-import hidden by default")
		}
	})

	t.Run("users.html exposes owner management hooks", func(t *testing.T) {
		html := read("users.html")
		if strings.Contains(html, "app.js") {
			t.Fatalf("web/users.html should load users.js, not app.js")
		}
		for _, hook := range []string{`id="nav-users"`, `id="user-role"`, `id="logout-btn"`, `id="create-user-form"`, `id="users-list"`, `src="/users.js"`} {
			if !strings.Contains(html, hook) {
				t.Fatalf("web/users.html missing %s", hook)
			}
		}
	})

	t.Run("sw.js stays pass-through without Cache API", func(t *testing.T) {
		sw := read("sw.js")
		if strings.Contains(sw, "caches.") {
			t.Fatalf("web/sw.js must not cache authenticated responses")
		}
	})
}

func TestAuthAndUsersStayLiveWithoutCache(t *testing.T) {
	authStore := &stubAuthStore{
		sessions: map[string]auth.User{
			"owner-tok": {ID: "1", Name: "Owner V1", Email: "o@ex.com", Role: auth.RoleOwner, Active: true},
		},
		users: []auth.User{
			{ID: "1", Name: "Owner V1", Email: "o@ex.com", Role: auth.RoleOwner, Active: true},
		},
	}
	recStore := &stubRecommendationsStore{}
	movStore := &stubMovementsStore{}
	portfolioCache := portfolio.NewCachedService(nil, exchange.NewCachedClient(exchange.Client{}, exchange.DefaultCacheTTL, nil), exchange.DefaultCacheTTL, nil)
	imp := &imports{pending: map[string]preview{}, onConfirm: portfolioCache.Invalidate}
	handler := newMux(nil, authStore, recommendations.NewCachedStore(recStore), movements.NewCachedStore(movStore), &stubLettersStore{}, &stubLettersObjectStore{}, &stubLettersExtractor{}, portfolioCache, imp, makeStubWebDir(t))

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "owner-tok"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	w1 := get("/api/auth/me")
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), "Owner V1") {
		t.Fatalf("first GET /api/auth/me = %d body=%s", w1.Code, w1.Body.String())
	}
	authStore.sessions["owner-tok"] = auth.User{ID: "1", Name: "Owner V2", Email: "o@ex.com", Role: auth.RoleOwner, Active: true}
	w2 := get("/api/auth/me")
	if w2.Code != http.StatusOK || !strings.Contains(w2.Body.String(), "Owner V2") {
		t.Fatalf("second GET /api/auth/me = %d body=%s", w2.Code, w2.Body.String())
	}
	if authStore.getSessionCalls != 2 {
		t.Fatalf("GetSessionUser calls = %d, want 2 (sem cache)", authStore.getSessionCalls)
	}

	u1 := get("/api/users")
	if u1.Code != http.StatusOK || !strings.Contains(u1.Body.String(), "Owner V1") {
		t.Fatalf("first GET /api/users = %d body=%s", u1.Code, u1.Body.String())
	}
	authStore.users = append(authStore.users, auth.User{ID: "2", Name: "Manager New", Email: "m@ex.com", Role: auth.RoleManager, Active: true})
	u2 := get("/api/users")
	if u2.Code != http.StatusOK || !strings.Contains(u2.Body.String(), "Manager New") {
		t.Fatalf("second GET /api/users = %d body=%s", u2.Code, u2.Body.String())
	}
	if authStore.listUsersCalls != 2 {
		t.Fatalf("ListUsers calls = %d, want 2 (sem cache)", authStore.listUsersCalls)
	}
}

func TestImportOnConfirmInvalidatesOnlyPortfolioCache(t *testing.T) {
	authStore := &stubAuthStore{
		sessions: map[string]auth.User{
			"owner-tok": {ID: "1", Name: "Owner", Email: "o@ex.com", Role: auth.RoleOwner, Active: true},
		},
	}
	recStore := &stubRecommendationsStore{}
	movStore := &stubMovementsStore{}
	portfolioCache := portfolio.NewCachedService(nil, exchange.NewCachedClient(exchange.Client{}, exchange.DefaultCacheTTL, nil), exchange.DefaultCacheTTL, nil)
	confirmCalls := 0
	imp := &imports{
		pending: map[string]preview{
			"tok-1": {date: "2026-01-01", created: time.Now()},
		},
		onConfirm: func() {
			confirmCalls++
			portfolioCache.Invalidate()
		},
	}
	handler := newMux(nil, authStore, recommendations.NewCachedStore(recStore), movements.NewCachedStore(movStore), &stubLettersStore{}, &stubLettersObjectStore{}, &stubLettersExtractor{}, portfolioCache, imp, makeStubWebDir(t))

	doReq := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: "owner-tok"})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		return w
	}

	// Aquece os caches de recomendações e movimentações.
	if w := doReq(http.MethodGet, "/api/recommendations", ""); w.Code != http.StatusOK {
		t.Fatalf("GET /api/recommendations = %d", w.Code)
	}
	if w := doReq(http.MethodGet, "/api/movements", ""); w.Code != http.StatusOK {
		t.Fatalf("GET /api/movements = %d", w.Code)
	}

	// Corpo inválido na confirmação e cancelamento não devem disparar onConfirm.
	if w := doReq(http.MethodPost, "/api/import/tok-1/confirm", "{invalid"); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid confirm = %d, want 400", w.Code)
	}
	if w := doReq(http.MethodDelete, "/api/import/tok-1", ""); w.Code != http.StatusOK {
		t.Fatalf("cancel import = %d, want 200", w.Code)
	}
	if confirmCalls != 0 {
		t.Fatalf("onConfirm calls = %d, want 0 em falha/cancelamento", confirmCalls)
	}

	// Simula confirmação bem-sucedida da importação de carteira: não deve invalidar recomendações nem movimentações.
	imp.onConfirm()
	if w := doReq(http.MethodGet, "/api/recommendations", ""); w.Code != http.StatusOK {
		t.Fatalf("GET /api/recommendations after confirm = %d", w.Code)
	}
	if w := doReq(http.MethodGet, "/api/movements", ""); w.Code != http.StatusOK {
		t.Fatalf("GET /api/movements after confirm = %d", w.Code)
	}
	if recStore.listCalls != 1 {
		t.Fatalf("recommendations List calls = %d, want 1 (cache preservado)", recStore.listCalls)
	}
	if movStore.listCalls != 1 {
		t.Fatalf("movements List calls = %d, want 1 (cache preservado)", movStore.listCalls)
	}
}
