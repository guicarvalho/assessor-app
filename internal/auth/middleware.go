package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const SessionCookieName = "assessor_session"

type userContextKey struct{}

// Store abstrai as operações de autenticação e usuários usadas pelos handlers HTTP e middleware.
type Store interface {
	Authenticate(ctx context.Context, email, password string) (User, error)
	CreateSession(ctx context.Context, userID string) (string, time.Time, error)
	GetSessionUser(ctx context.Context, rawToken string) (User, error)
	DeleteSession(ctx context.Context, rawToken string) error
	ListUsers(ctx context.Context) ([]User, error)
	CreateUser(ctx context.Context, name, email, password, role string) (User, error)
	UpdateUser(ctx context.Context, id string, role *string, active *bool) (User, error)
	ResetPassword(ctx context.Context, id, password string) error
	DeleteUser(ctx context.Context, id string) error
}

type sqlStore struct {
	db *sql.DB
}

// NewSQLStore adapta um *sql.DB para a interface Store.
func NewSQLStore(db *sql.DB) Store {
	return &sqlStore{db: db}
}

func (s *sqlStore) Authenticate(ctx context.Context, email, password string) (User, error) {
	return Authenticate(ctx, s.db, email, password)
}

func (s *sqlStore) CreateSession(ctx context.Context, userID string) (string, time.Time, error) {
	return CreateSession(ctx, s.db, userID)
}

func (s *sqlStore) GetSessionUser(ctx context.Context, rawToken string) (User, error) {
	return GetSessionUser(ctx, s.db, rawToken)
}

func (s *sqlStore) DeleteSession(ctx context.Context, rawToken string) error {
	return DeleteSession(ctx, s.db, rawToken)
}

func (s *sqlStore) ListUsers(ctx context.Context) ([]User, error) {
	return ListUsers(ctx, s.db)
}

func (s *sqlStore) CreateUser(ctx context.Context, name, email, password, role string) (User, error) {
	return CreateUser(ctx, s.db, name, email, password, role)
}

func (s *sqlStore) UpdateUser(ctx context.Context, id string, role *string, active *bool) (User, error) {
	return UpdateUser(ctx, s.db, id, role, active)
}

func (s *sqlStore) ResetPassword(ctx context.Context, id, password string) error {
	return ResetPassword(ctx, s.db, id, password)
}

func (s *sqlStore) DeleteUser(ctx context.Context, id string) error {
	return DeleteUser(ctx, s.db, id)
}

// SetSessionCookie grava o cookie assessor_session alinhado ao SessionTTL.
func SetSessionCookie(w http.ResponseWriter, r *http.Request, rawToken string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   int(SessionTTL / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
	})
}

// ClearSessionCookie expira o cookie assessor_session no navegador.
func ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   r.TLS != nil,
	})
}

// SessionTokenFromRequest extrai o valor bruto do cookie assessor_session.
func SessionTokenFromRequest(r *http.Request) string {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// WithUser injeta o usuário autenticado no contexto da requisição.
func WithUser(ctx context.Context, user User) context.Context {
	return context.WithValue(ctx, userContextKey{}, user)
}

// UserFromContext recupera o usuário autenticado injetado por RequireAuth.
func UserFromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userContextKey{}).(User)
	return u, ok
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func isAPIOrJS(path string) bool {
	return strings.HasPrefix(path, "/api/") || strings.HasSuffix(path, ".js")
}

// RequireAuth exige sessão válida e aplica Cache-Control: no-store.
// Rotas /api/* e *.js recebem 401 JSON; demais rotas (HTML/CSV) redirecionam 302 para /login.
func RequireAuth(store Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token := SessionTokenFromRequest(r)
		user, err := store.GetSessionUser(r.Context(), token)
		if err != nil {
			if isAPIOrJS(r.URL.Path) {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": ErrUnauthorized.Error()})
				return
			}
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), user)))
	})
}

// RequireOwner exige que o usuário autenticado no contexto tenha perfil owner.
func RequireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user, ok := UserFromContext(r.Context())
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": ErrUnauthorized.Error()})
			return
		}
		if user.Role != RoleOwner {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "acesso negado"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireManager exige que o usuário autenticado no contexto tenha perfil manager.
func RequireManager(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		user, ok := UserFromContext(r.Context())
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": ErrUnauthorized.Error()})
			return
		}
		if user.Role != RoleManager {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "acesso negado"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
