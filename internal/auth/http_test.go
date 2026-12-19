package auth

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type fakeStore struct {
	authFn        func(ctx context.Context, email, password string) (User, error)
	createSessFn  func(ctx context.Context, userID string) (string, time.Time, error)
	getSessUserFn func(ctx context.Context, rawToken string) (User, error)
	deleteSessFn  func(ctx context.Context, rawToken string) error
	listUsersFn   func(ctx context.Context) ([]User, error)
	createUserFn  func(ctx context.Context, name, email, password, role string) (User, error)
	updateUserFn  func(ctx context.Context, id string, role *string, active *bool) (User, error)
	resetPassFn   func(ctx context.Context, id, password string) error
	deleteUserFn  func(ctx context.Context, id string) error
}

func (f *fakeStore) Authenticate(ctx context.Context, email, password string) (User, error) {
	if f.authFn != nil {
		return f.authFn(ctx, email, password)
	}
	return User{}, ErrInvalidCredentials
}
func (f *fakeStore) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	if f.createSessFn != nil {
		return f.createSessFn(ctx, userID)
	}
	return "tok-123", time.Now().UTC().Add(SessionTTL), nil
}
func (f *fakeStore) GetSessionUser(ctx context.Context, rawToken string) (User, error) {
	if f.getSessUserFn != nil {
		return f.getSessUserFn(ctx, rawToken)
	}
	return User{}, ErrUnauthorized
}
func (f *fakeStore) DeleteSession(ctx context.Context, rawToken string) error {
	if f.deleteSessFn != nil {
		return f.deleteSessFn(ctx, rawToken)
	}
	return nil
}
func (f *fakeStore) ListUsers(ctx context.Context) ([]User, error) {
	if f.listUsersFn != nil {
		return f.listUsersFn(ctx)
	}
	return []User{}, nil
}
func (f *fakeStore) CreateUser(ctx context.Context, name, email, password, role string) (User, error) {
	if f.createUserFn != nil {
		return f.createUserFn(ctx, name, email, password, role)
	}
	return User{}, ErrInvalidInput
}
func (f *fakeStore) UpdateUser(ctx context.Context, id string, role *string, active *bool) (User, error) {
	if f.updateUserFn != nil {
		return f.updateUserFn(ctx, id, role, active)
	}
	return User{}, ErrNotFound
}
func (f *fakeStore) ResetPassword(ctx context.Context, id, password string) error {
	if f.resetPassFn != nil {
		return f.resetPassFn(ctx, id, password)
	}
	return ErrNotFound
}
func (f *fakeStore) DeleteUser(ctx context.Context, id string) error {
	if f.deleteUserFn != nil {
		return f.deleteUserFn(ctx, id)
	}
	return ErrNotFound
}

func sampleUser(role string) User {
	return User{
		ID:        "11111111-1111-1111-1111-111111111111",
		Name:      "Maria Silva",
		Email:     "maria@exemplo.com",
		Role:      role,
		Active:    true,
		CreatedAt: time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 12, 19, 13, 0, 0, 0, time.UTC),
	}
}

func newJSONRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func assertNoStore(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if got := w.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want %q", got, "no-store")
	}
}

func assertNoPasswordHash(t *testing.T, body string) {
	t.Helper()
	if strings.Contains(body, "password_hash") {
		t.Fatalf("resposta expôs password_hash: %s", body)
	}
}

func TestRequireAuthAndRequireOwner(t *testing.T) {
	fs := &fakeStore{
		getSessUserFn: func(_ context.Context, rawToken string) (User, error) {
			switch rawToken {
			case "owner-tok":
				return sampleUser(RoleOwner), nil
			case "mgr-tok":
				return sampleUser(RoleManager), nil
			default:
				return User{}, ErrUnauthorized
			}
		},
	}

	okHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := UserFromContext(r.Context())
		if !ok {
			t.Fatal("esperava usuário no contexto")
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(u.Role))
	})

	t.Run("html unauthenticated redirects to login", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/positions", nil)
		RequireAuth(fs, okHandler).ServeHTTP(w, req)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/login" {
			t.Fatalf("status=%d location=%q", w.Code, w.Header().Get("Location"))
		}
		assertNoStore(t, w)
	})

	t.Run("api unauthenticated returns 401 json", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/portfolio", nil)
		RequireAuth(fs, okHandler).ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		var resp map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp["error"] == "" {
			t.Fatalf("esperava erro json, obtido %q", w.Body.String())
		}
	})

	t.Run("js unauthenticated returns 401 json", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
		RequireAuth(fs, okHandler).ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("require owner denies manager with 403", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "mgr-tok"})
		RequireAuth(fs, RequireOwner(okHandler)).ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("require owner allows owner", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/users", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "owner-tok"})
		RequireAuth(fs, RequireOwner(okHandler)).ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != RoleOwner {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})
}

func TestLoginLogoutAndMe(t *testing.T) {
	var deletedToken string
	fs := &fakeStore{
		authFn: func(_ context.Context, email, password string) (User, error) {
			if email == "maria@exemplo.com" && password == "segredo" {
				return sampleUser(RoleOwner), nil
			}
			return User{}, ErrInvalidCredentials
		},
		createSessFn: func(_ context.Context, userID string) (string, time.Time, error) {
			return "opaque-token", time.Now().UTC().Add(SessionTTL), nil
		},
		getSessUserFn: func(_ context.Context, rawToken string) (User, error) {
			if rawToken == "opaque-token" {
				return sampleUser(RoleOwner), nil
			}
			return User{}, ErrUnauthorized
		},
		deleteSessFn: func(_ context.Context, rawToken string) error {
			deletedToken = rawToken
			return nil
		},
	}
	h := NewHTTPHandler(fs)

	t.Run("login invalid json returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", "{bad")
		h.Login(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("login wrong content-type returns 415", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"email":"a@b.com","password":"x"}`))
		req.Header.Set("Content-Type", "text/plain")
		h.Login(w, req)
		if w.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("login oversized body returns 413", func(t *testing.T) {
		w := httptest.NewRecorder()
		big := `{"email":"a@b.com","password":"` + strings.Repeat("x", maxAuthBodyBytes+10) + `"}`
		req := newJSONRequest(http.MethodPost, "/api/auth/login", big)
		h.Login(w, req)
		if w.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("login missing fields returns 400", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"","password":""}`)
		h.Login(w, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
	})

	t.Run("login wrong credentials returns generic 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"maria@exemplo.com","password":"errada"}`)
		h.Login(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		assertNoPasswordHash(t, w.Body.String())
	})

	t.Run("login success sets cookie without Secure on HTTP", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"maria@exemplo.com","password":"segredo"}`)
		h.Login(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		assertNoPasswordHash(t, w.Body.String())
		cookies := w.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("esperava 1 cookie, obtido %d", len(cookies))
		}
		c := cookies[0]
		if c.Name != SessionCookieName || c.Value != "opaque-token" || !c.HttpOnly || c.Path != "/" || c.MaxAge != 604800 || c.SameSite != http.SameSiteLaxMode || c.Secure {
			t.Fatalf("cookie inesperado: %+v", c)
		}
	})

	t.Run("login success sets Secure on TLS", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"maria@exemplo.com","password":"segredo"}`)
		req.TLS = &tls.ConnectionState{}
		h.Login(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d", w.Code)
		}
		c := w.Result().Cookies()[0]
		if !c.Secure {
			t.Fatalf("esperava Secure=true em TLS: %+v", c)
		}
	})

	t.Run("logout deletes session and expires cookie", func(t *testing.T) {
		deletedToken = ""
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "opaque-token"})
		h.Logout(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		if deletedToken != "opaque-token" {
			t.Fatalf("deletedToken=%q, want opaque-token", deletedToken)
		}
		c := w.Result().Cookies()[0]
		if c.Name != SessionCookieName || c.MaxAge >= 0 {
			t.Fatalf("cookie deveria estar expirado: %+v", c)
		}
	})

	t.Run("me returns 200 with user or 401", func(t *testing.T) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		req = req.WithContext(WithUser(req.Context(), sampleUser(RoleManager)))
		h.Me(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		assertNoPasswordHash(t, w.Body.String())

		wUnauth := httptest.NewRecorder()
		reqUnauth := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
		h.Me(wUnauth, reqUnauth)
		if wUnauth.Code != http.StatusUnauthorized {
			t.Fatalf("status=%d body=%s", wUnauth.Code, wUnauth.Body.String())
		}
		assertNoStore(t, wUnauth)
	})
}

func TestUsersEndpoints(t *testing.T) {
	u := sampleUser(RoleManager)
	fs := &fakeStore{
		listUsersFn: func(context.Context) ([]User, error) {
			return []User{u}, nil
		},
		createUserFn: func(_ context.Context, name, email, password, role string) (User, error) {
			switch email {
			case "dup@exemplo.com":
				return User{}, ErrEmailExists
			case "":
				return User{}, ErrInvalidInput
			default:
				return sampleUser(role), nil
			}
		},
		updateUserFn: func(_ context.Context, id string, role *string, active *bool) (User, error) {
			switch id {
			case "bad-id":
				return User{}, ErrInvalidInput
			case "missing":
				return User{}, ErrNotFound
			case "last-owner":
				return User{}, ErrLastOwner
			default:
				out := sampleUser(RoleOwner)
				if role != nil {
					out.Role = *role
				}
				if active != nil {
					out.Active = *active
				}
				return out, nil
			}
		},
		resetPassFn: func(_ context.Context, id, password string) error {
			switch id {
			case "bad-id":
				return ErrInvalidInput
			case "missing":
				return ErrNotFound
			default:
				if password == "" {
					return ErrInvalidInput
				}
				return nil
			}
		},
		deleteUserFn: func(_ context.Context, id string) error {
			switch id {
			case "bad-id":
				return ErrInvalidInput
			case "missing":
				return ErrNotFound
			case "last-owner":
				return ErrLastOwner
			default:
				return nil
			}
		},
	}
	h := NewHTTPHandler(fs)

	t.Run("GET /api/users returns 200 without password_hash", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.ListUsers(w, httptest.NewRequest(http.MethodGet, "/api/users", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		assertNoPasswordHash(t, w.Body.String())
	})

	t.Run("POST /api/users 201, 400, 409, 415", func(t *testing.T) {
		w := httptest.NewRecorder()
		h.CreateUser(w, newJSONRequest(http.MethodPost, "/api/users", `{"name":"A","email":"a@b.com","password":"p","role":"manager"}`))
		if w.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
		assertNoStore(t, w)
		assertNoPasswordHash(t, w.Body.String())

		wBadJSON := httptest.NewRecorder()
		h.CreateUser(wBadJSON, newJSONRequest(http.MethodPost, "/api/users", `{bad`))
		if wBadJSON.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", wBadJSON.Code, wBadJSON.Body.String())
		}
		assertNoStore(t, wBadJSON)

		w400 := httptest.NewRecorder()
		h.CreateUser(w400, newJSONRequest(http.MethodPost, "/api/users", `{"name":"A","email":"","password":"p","role":"manager"}`))
		if w400.Code != http.StatusBadRequest {
			t.Fatalf("status=%d body=%s", w400.Code, w400.Body.String())
		}
		assertNoStore(t, w400)

		w409 := httptest.NewRecorder()
		h.CreateUser(w409, newJSONRequest(http.MethodPost, "/api/users", `{"name":"A","email":"dup@exemplo.com","password":"p","role":"manager"}`))
		if w409.Code != http.StatusConflict {
			t.Fatalf("status=%d body=%s", w409.Code, w409.Body.String())
		}
		assertNoStore(t, w409)

		w415 := httptest.NewRecorder()
		h.CreateUser(w415, httptest.NewRequest(http.MethodPost, "/api/users", strings.NewReader(`{}`)))
		if w415.Code != http.StatusUnsupportedMediaType {
			t.Fatalf("status=%d body=%s", w415.Code, w415.Body.String())
		}
		assertNoStore(t, w415)
	})

	t.Run("PATCH /api/users/{id} 200, 400, 404, 409", func(t *testing.T) {
		call := func(id, body string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			req := newJSONRequest(http.MethodPatch, "/api/users/"+id, body)
			req.SetPathValue("id", id)
			h.UpdateUser(w, req)
			assertNoStore(t, w)
			return w
		}
		if w := call("ok", `{"role":"manager"}`); w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if w := call("ok", `{bad`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 malformed json, got %d", w.Code)
		}
		if w := call("ok", `{}`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 empty patch, got %d", w.Code)
		}
		if w := call("bad-id", `{"active":false}`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 bad-id, got %d", w.Code)
		}
		if w := call("missing", `{"active":false}`); w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", w.Code)
		}
		if w := call("last-owner", `{"active":false}`); w.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", w.Code)
		}
	})

	t.Run("POST /api/users/{id}/password 200, 400, 404", func(t *testing.T) {
		call := func(id, body string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			req := newJSONRequest(http.MethodPost, "/api/users/"+id+"/password", body)
			req.SetPathValue("id", id)
			h.ResetPassword(w, req)
			assertNoStore(t, w)
			return w
		}
		if w := call("ok", `{"password":"nova"}`); w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if w := call("ok", `{bad`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 malformed json, got %d", w.Code)
		}
		if w := call("ok", `{"password":""}`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
		if w := call("bad-id", `{"password":"nova"}`); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
		if w := call("missing", `{"password":"nova"}`); w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", w.Code)
		}
	})

	t.Run("DELETE /api/users/{id} 200, 400, 404, 409", func(t *testing.T) {
		call := func(id string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodDelete, "/api/users/"+id, nil)
			req.SetPathValue("id", id)
			h.DeleteUser(w, req)
			assertNoStore(t, w)
			return w
		}
		if w := call("ok"); w.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", w.Code, w.Body.String())
		}
		if w := call("bad-id"); w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
		if w := call("missing"); w.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", w.Code)
		}
		if w := call("last-owner"); w.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d", w.Code)
		}
	})
}

func TestLoginRateLimit(t *testing.T) {
	h := NewHTTPHandler(&fakeStore{})
	for i := 0; i < loginRateLimit; i++ {
		w := httptest.NewRecorder()
		req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"x@y.com","password":"bad"}`)
		req.RemoteAddr = "198.51.100.10:12345"
		h.Login(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status=%d, want 401", i+1, w.Code)
		}
	}
	w := httptest.NewRecorder()
	req := newJSONRequest(http.MethodPost, "/api/auth/login", `{"email":"x@y.com","password":"bad"}`)
	req.RemoteAddr = "198.51.100.10:12345"
	h.Login(w, req)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited request: status=%d, want 429", w.Code)
	}
	assertNoStore(t, w)
}
