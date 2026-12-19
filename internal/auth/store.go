package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	RoleOwner   = "owner"
	RoleManager = "manager"

	// SessionTTL mantém user_sessions.expires_at alinhado ao cookie Max-Age=604800 (7 dias).
	SessionTTL = 7 * 24 * time.Hour

	defaultOwnerName = "Proprietário"
	sessionTokenLen  = 32
	authLockKey      = "assessor:auth:users"
)

var (
	ErrInvalidInput       = errors.New("dados inválidos")
	ErrInvalidCredentials = errors.New("e-mail ou senha inválidos")
	ErrUnauthorized       = errors.New("não autenticado")
	ErrNotFound           = errors.New("usuário não encontrado")
	ErrEmailExists        = errors.New("e-mail já cadastrado")
	ErrLastOwner          = errors.New("não é possível remover, desativar ou rebaixar o último proprietário ativo")
	ErrBootstrapMissing   = errors.New("nenhum usuário cadastrado: defina BOOTSTRAP_OWNER_EMAIL e BOOTSTRAP_OWNER_PASSWORD")
)

// User representa o DTO público de usuário sem hash de senha.
type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NormalizeEmail aplica normalização canônica para gravação e busca de e-mails.
func NormalizeEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func isValidRole(role string) bool {
	return role == RoleOwner || role == RoleManager
}

// HashSessionToken calcula o SHA-256 hex do token opaco de sessão.
func HashSessionToken(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

// GenerateSessionToken gera um token aleatório opaco de 32 bytes em hex.
func GenerateSessionToken() (string, error) {
	b := make([]byte, sessionTokenLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// BootstrapOwner cria o primeiro proprietário sob advisory lock apenas quando users está vazia.
func BootstrapOwner(ctx context.Context, db *sql.DB, email, password, name string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := acquireAuthLock(ctx, tx); err != nil {
		return err
	}

	var count int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return tx.Commit()
	}

	email = NormalizeEmail(email)
	if email == "" || password == "" {
		return ErrBootstrapMissing
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = defaultOwnerName
	}

	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO users (name, email, password_hash, role, active) VALUES ($1, $2, $3, $4, true)`,
		name, email, hash, RoleOwner,
	); err != nil {
		return mapPGError(err)
	}
	return tx.Commit()
}

// dummyPasswordHash é usado quando o e-mail não existe para manter o custo de Argon2id uniforme.
const dummyPasswordHash = "$argon2id$v=19$m=65536,t=3,p=2$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// Authenticate valida e-mail, senha e status ativo do usuário.
func Authenticate(ctx context.Context, db *sql.DB, email, password string) (User, error) {
	email = NormalizeEmail(email)
	if email == "" || password == "" {
		return User{}, ErrInvalidCredentials
	}

	var u User
	var passwordHash string
	err := db.QueryRowContext(
		ctx,
		`SELECT id, name, email, role, active, created_at, updated_at, password_hash FROM users WHERE email = $1`,
		email,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt, &passwordHash)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			_ = VerifyPassword(dummyPasswordHash, password)
			return User{}, ErrInvalidCredentials
		}
		return User{}, err
	}
	valid := VerifyPassword(passwordHash, password)
	if !valid || !u.Active {
		return User{}, ErrInvalidCredentials
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

// CreateSession persiste uma nova sessão opaca com TTL de 7 dias e retorna o token bruto.
func CreateSession(ctx context.Context, db *sql.DB, userID string) (string, time.Time, error) {
	rawToken, err := GenerateSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expiresAt := time.Now().UTC().Add(SessionTTL)
	if _, err := db.ExecContext(
		ctx,
		`INSERT INTO user_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		HashSessionToken(rawToken), userID, expiresAt,
	); err != nil {
		return "", time.Time{}, mapPGError(err)
	}
	return rawToken, expiresAt, nil
}

// GetSessionUser resolve um token de sessão válido de um usuário ativo.
func GetSessionUser(ctx context.Context, db *sql.DB, rawToken string) (User, error) {
	if rawToken == "" {
		return User{}, ErrUnauthorized
	}
	var u User
	err := db.QueryRowContext(
		ctx,
		`SELECT u.id, u.name, u.email, u.role, u.active, u.created_at, u.updated_at
		   FROM user_sessions s
		   JOIN users u ON u.id = s.user_id
		  WHERE s.token_hash = $1
		    AND s.expires_at > now()
		    AND u.active = true`,
		HashSessionToken(rawToken),
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrUnauthorized
		}
		return User{}, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

// DeleteSession remove uma sessão pelo token bruto (idempotente).
func DeleteSession(ctx context.Context, db *sql.DB, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	_, err := db.ExecContext(ctx, `DELETE FROM user_sessions WHERE token_hash = $1`, HashSessionToken(rawToken))
	return err
}

// ListUsers retorna todos os usuários ordenados por created_at ASC, email ASC.
func ListUsers(ctx context.Context, db *sql.DB) ([]User, error) {
	rows, err := db.QueryContext(
		ctx,
		`SELECT id, name, email, role, active, created_at, updated_at
		   FROM users
		  ORDER BY created_at ASC, email ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return nil, err
		}
		u.CreatedAt = u.CreatedAt.UTC()
		u.UpdatedAt = u.UpdatedAt.UTC()
		users = append(users, u)
	}
	return users, rows.Err()
}

// CreateUser cadastra um novo usuário com e-mail normalizado e senha argon2id.
func CreateUser(ctx context.Context, db *sql.DB, name, email, password, role string) (User, error) {
	name = strings.TrimSpace(name)
	email = NormalizeEmail(email)
	if name == "" || email == "" || password == "" || !isValidRole(role) {
		return User{}, ErrInvalidInput
	}
	hash, err := HashPassword(password)
	if err != nil {
		return User{}, err
	}

	var u User
	err = db.QueryRowContext(
		ctx,
		`INSERT INTO users (name, email, password_hash, role, active)
		 VALUES ($1, $2, $3, $4, true)
		 RETURNING id, name, email, role, active, created_at, updated_at`,
		name, email, hash, role,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, mapPGError(err)
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

// UpdateUser altera perfil e/ou status ativo sob advisory lock, preservando ao menos um owner ativo.
func UpdateUser(ctx context.Context, db *sql.DB, id string, role *string, active *bool) (User, error) {
	if id == "" || (role == nil && active == nil) {
		return User{}, ErrInvalidInput
	}
	if role != nil && !isValidRole(*role) {
		return User{}, ErrInvalidInput
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback()

	if err := acquireAuthLock(ctx, tx); err != nil {
		return User{}, err
	}

	var curRole string
	var curActive bool
	err = tx.QueryRowContext(ctx, `SELECT role, active FROM users WHERE id = $1`, id).Scan(&curRole, &curActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		}
		return User{}, mapPGError(err)
	}

	newRole := curRole
	if role != nil {
		newRole = *role
	}
	newActive := curActive
	if active != nil {
		newActive = *active
	}

	if curRole == RoleOwner && curActive && (newRole != RoleOwner || !newActive) {
		if err := ensureAnotherActiveOwner(ctx, tx, id); err != nil {
			return User{}, err
		}
	}

	var u User
	err = tx.QueryRowContext(
		ctx,
		`UPDATE users
		    SET role = $2, active = $3, updated_at = now()
		  WHERE id = $1
		  RETURNING id, name, email, role, active, created_at, updated_at`,
		id, newRole, newActive,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.Active, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		return User{}, mapPGError(err)
	}

	if !newActive {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, id); err != nil {
			return User{}, err
		}
	}

	if err := tx.Commit(); err != nil {
		return User{}, err
	}
	u.CreatedAt = u.CreatedAt.UTC()
	u.UpdatedAt = u.UpdatedAt.UTC()
	return u, nil
}

// ResetPassword redefine a senha do usuário e revoga todas as suas sessões na mesma transação.
func ResetPassword(ctx context.Context, db *sql.DB, id, password string) error {
	if id == "" || password == "" {
		return ErrInvalidInput
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(
		ctx,
		`UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`,
		id, hash,
	)
	if err != nil {
		return mapPGError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM user_sessions WHERE user_id = $1`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteUser remove definitivamente o usuário sob advisory lock, preservando ao menos um owner ativo.
func DeleteUser(ctx context.Context, db *sql.DB, id string) error {
	if id == "" {
		return ErrInvalidInput
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := acquireAuthLock(ctx, tx); err != nil {
		return err
	}

	var curRole string
	var curActive bool
	err = tx.QueryRowContext(ctx, `SELECT role, active FROM users WHERE id = $1`, id).Scan(&curRole, &curActive)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return mapPGError(err)
	}

	if curRole == RoleOwner && curActive {
		if err := ensureAnotherActiveOwner(ctx, tx, id); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id); err != nil {
		return mapPGError(err)
	}
	return tx.Commit()
}

func acquireAuthLock(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, authLockKey)
	return err
}

func ensureAnotherActiveOwner(ctx context.Context, tx *sql.Tx, excludeID string) error {
	var remaining int
	if err := tx.QueryRowContext(
		ctx,
		`SELECT COUNT(*) FROM users WHERE role = $1 AND active = true AND id <> $2`,
		RoleOwner, excludeID,
	).Scan(&remaining); err != nil {
		return err
	}
	if remaining == 0 {
		return ErrLastOwner
	}
	return nil
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			if pgErr.ConstraintName == "users_email_key" {
				return ErrEmailExists
			}
		case "22P02":
			return ErrInvalidInput
		}
	}
	return err
}
