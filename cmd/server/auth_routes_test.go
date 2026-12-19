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
)

type stubAuthStore struct {
	sessions map[string]auth.User
}

func (s *stubAuthStore) Authenticate(context.Context, string, string) (auth.User, error) {
	return auth.User{}, auth.ErrInvalidCredentials
}
func (s *stubAuthStore) CreateSession(context.Context, string) (string, time.Time, error) {
	return "new-tok", time.Now().UTC().Add(auth.SessionTTL), nil
}
func (s *stubAuthStore) GetSessionUser(_ context.Context, rawToken string) (auth.User, error) {
	if u, ok := s.sessions[rawToken]; ok {
		return u, nil
	}
	return auth.User{}, auth.ErrUnauthorized
}
func (s *stubAuthStore) DeleteSession(context.Context, string) error { return nil }
func (s *stubAuthStore) ListUsers(context.Context) ([]auth.User, error) {
	return []auth.User{}, nil
}
func (s *stubAuthStore) CreateUser(context.Context, string, string, string, string) (auth.User, error) {
	return auth.User{}, auth.ErrInvalidInput
}
func (s *stubAuthStore) UpdateUser(context.Context, string, *string, *bool) (auth.User, error) {
	return auth.User{}, auth.ErrNotFound
}
func (s *stubAuthStore) ResetPassword(context.Context, string, string) error { return auth.ErrNotFound }
func (s *stubAuthStore) DeleteUser(context.Context, string) error            { return auth.ErrNotFound }

func makeStubWebDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"index.html":           "<html>index</html>",
		"positions.html":       "<html>positions</html>",
		"login.html":           "<html>login</html>",
		"users.html":           "<html>users</html>",
		"app.js":               "console.log('app')",
		"login.js":             "console.log('login')",
		"users.js":             "console.log('users')",
		"style.css":            "body{}",
		"carteira.csv":         "data_base;ativo\n",
		"logo-dark.svg":        "<svg/>",
		"logo-light.svg":       "<svg/>",
		"icon.svg":             "<svg/>",
		"icon-192.png":         "png",
		"icon-512.png":         "png",
		"manifest.webmanifest": "{}",
		"sw.js":                "// sw",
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
	handler := newMux(nil, store, imp, makeStubWebDir(t))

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
			"/style.css",
			"/login.js",
			"/logo-dark.svg",
			"/logo-light.svg",
			"/icon.svg",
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
	})

	t.Run("unauthenticated protected routes redirect or return 401", func(t *testing.T) {
		redirects := []string{"/", "/index.html", "/positions", "/positions.html", "/users", "/users.html", "/carteira.csv"}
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
			{http.MethodGet, "/users.js"},
			{http.MethodGet, "/api/auth/me"},
			{http.MethodGet, "/api/portfolio"},
			{http.MethodGet, "/api/portfolio/history"},
			{http.MethodGet, "/api/dates"},
			{http.MethodPost, "/api/import"},
			{http.MethodPost, "/api/import/tok/confirm"},
			{http.MethodDelete, "/api/import/tok"},
			{http.MethodGet, "/api/users"},
			{http.MethodPost, "/api/users"},
			{http.MethodPatch, "/api/users/1"},
			{http.MethodPost, "/api/users/1/password"},
			{http.MethodDelete, "/api/users/1"},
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

	t.Run("manager allowed on read routes and denied 403 on owner routes", func(t *testing.T) {
		allowed := []string{"/", "/index.html", "/positions", "/positions.html", "/app.js", "/api/auth/me"}
		for _, path := range allowed {
			w := doReq(http.MethodGet, path, "manager-tok", "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s as manager = %d, want 200", path, w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s as manager missing Cache-Control: no-store", path)
			}
		}
		forbidden := []struct{ method, path string }{
			{http.MethodGet, "/carteira.csv"},
			{http.MethodPost, "/api/import"},
			{http.MethodPost, "/api/import/tok/confirm"},
			{http.MethodDelete, "/api/import/tok"},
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

	t.Run("owner allowed on owner routes", func(t *testing.T) {
		allowed := []string{"/", "/index.html", "/positions", "/positions.html", "/app.js", "/carteira.csv", "/users", "/users.html", "/users.js", "/api/auth/me", "/api/users"}
		for _, path := range allowed {
			w := doReq(http.MethodGet, path, "owner-tok", "")
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s as owner = %d, want 200", path, w.Code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("GET %s as owner missing Cache-Control: no-store", path)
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
