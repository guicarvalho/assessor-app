package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func openAuthTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	ctx := context.Background()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != "assessor_test" {
		t.Fatal("banco assessor_test isolado obrigatório")
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE TABLE user_sessions, users CASCADE`); err != nil {
		t.Fatalf("falha ao limpar tabelas de auth: %v", err)
	}
	return db
}

func TestBootstrapOwnerIdempotentAndMissingEnv(t *testing.T) {
	db := openAuthTestDB(t)
	ctx := context.Background()

	if err := BootstrapOwner(ctx, db, "", "", ""); !errors.Is(err, ErrBootstrapMissing) {
		t.Fatalf("esperava ErrBootstrapMissing com users vazia, obteve: %v", err)
	}

	if err := BootstrapOwner(ctx, db, "  OWNER@Example.COM ", "senha-inicial", ""); err != nil {
		t.Fatalf("BootstrapOwner falhou: %v", err)
	}

	users, err := ListUsers(ctx, db)
	if err != nil {
		t.Fatalf("ListUsers falhou: %v", err)
	}
	if len(users) != 1 {
		t.Fatalf("esperava 1 usuário, obteve %d", len(users))
	}
	if users[0].Email != "owner@example.com" || users[0].Role != RoleOwner || users[0].Name != "Proprietário" || !users[0].Active {
		t.Fatalf("usuário bootstrap inesperado: %+v", users[0])
	}

	// Idempotente: mesmo sem credenciais ou com outras credenciais, não altera nem falha se users não estiver vazia.
	if err := BootstrapOwner(ctx, db, "", "", ""); err != nil {
		t.Fatalf("esperava idempotência quando users não está vazia, obteve: %v", err)
	}
	if err := BootstrapOwner(ctx, db, "outro@example.com", "outra-senha", "Outro"); err != nil {
		t.Fatalf("esperava idempotência com outro e-mail, obteve: %v", err)
	}
	users, err = ListUsers(ctx, db)
	if err != nil || len(users) != 1 || users[0].Email != "owner@example.com" {
		t.Fatalf("bootstrap não foi idempotente: %+v (err=%v)", users, err)
	}
}

func TestSessionLifecycleAndTokenHash(t *testing.T) {
	db := openAuthTestDB(t)
	ctx := context.Background()

	u, err := CreateUser(ctx, db, "Maria", "maria@example.com", "senha123", RoleManager)
	if err != nil {
		t.Fatalf("CreateUser falhou: %v", err)
	}

	before := time.Now().UTC()
	rawToken, expiresAt, err := CreateSession(ctx, db, u.ID)
	if err != nil {
		t.Fatalf("CreateSession falhou: %v", err)
	}
	if rawToken == "" {
		t.Fatal("rawToken vazio")
	}

	expectedTTL := 7 * 24 * time.Hour
	if diff := expiresAt.Sub(before.Add(expectedTTL)); diff < -time.Minute || diff > time.Minute {
		t.Fatalf("expiresAt fora do TTL de 7 dias: %v (antes=%v)", expiresAt, before)
	}

	sum := sha256.Sum256([]byte(rawToken))
	expectedHash := hex.EncodeToString(sum[:])
	var storedHash string
	if err := db.QueryRowContext(ctx, `SELECT token_hash FROM user_sessions WHERE user_id = $1`, u.ID).Scan(&storedHash); err != nil {
		t.Fatalf("falha ao consultar token_hash: %v", err)
	}
	if storedHash != expectedHash || storedHash == rawToken {
		t.Fatalf("token_hash incorreto: stored=%q expected=%q", storedHash, expectedHash)
	}

	got, err := GetSessionUser(ctx, db, rawToken)
	if err != nil {
		t.Fatalf("GetSessionUser falhou: %v", err)
	}
	if got.ID != u.ID || got.Role != RoleManager {
		t.Fatalf("usuário da sessão inesperado: %+v", got)
	}

	if err := DeleteSession(ctx, db, rawToken); err != nil {
		t.Fatalf("DeleteSession falhou: %v", err)
	}
	if _, err := GetSessionUser(ctx, db, rawToken); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("esperava ErrUnauthorized após DeleteSession, obteve: %v", err)
	}
}

func TestEmailNormalizationAndUniqueness(t *testing.T) {
	db := openAuthTestDB(t)
	ctx := context.Background()

	u, err := CreateUser(ctx, db, "Ana", "  Ana@Exemplo.COM ", "senha123", RoleOwner)
	if err != nil {
		t.Fatalf("CreateUser falhou: %v", err)
	}
	if u.Email != "ana@exemplo.com" {
		t.Fatalf("e-mail não normalizado: %q", u.Email)
	}

	if _, err := CreateUser(ctx, db, "Ana 2", "ana@exemplo.com", "outra", RoleManager); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("esperava ErrEmailExists para usuário ativo, obteve: %v", err)
	}

	// Cria segundo owner para poder desativar o primeiro e testar reserva de e-mail.
	if _, err := CreateUser(ctx, db, "Owner 2", "owner2@exemplo.com", "senha123", RoleOwner); err != nil {
		t.Fatalf("CreateUser owner2 falhou: %v", err)
	}
	inactive := false
	if _, err := UpdateUser(ctx, db, u.ID, nil, &inactive); err != nil {
		t.Fatalf("falha ao desativar usuário: %v", err)
	}

	if _, err := CreateUser(ctx, db, "Ana 3", "ANA@exemplo.com", "outra", RoleManager); !errors.Is(err, ErrEmailExists) {
		t.Fatalf("esperava ErrEmailExists para usuário desativado, obteve: %v", err)
	}
}

func TestLastActiveOwnerGuardConcurrent(t *testing.T) {
	db := openAuthTestDB(t)
	ctx := context.Background()

	o1, err := CreateUser(ctx, db, "Owner 1", "o1@example.com", "senha123", RoleOwner)
	if err != nil {
		t.Fatalf("CreateUser o1 falhou: %v", err)
	}
	o2, err := CreateUser(ctx, db, "Owner 2", "o2@example.com", "senha123", RoleOwner)
	if err != nil {
		t.Fatalf("CreateUser o2 falhou: %v", err)
	}

	// Com apenas 1 owner (depois de desativar o2), bloqueia desativação, rebaixamento e exclusão.
	managerRole := RoleManager
	inactive := false
	if _, err := UpdateUser(ctx, db, o2.ID, nil, &inactive); err != nil {
		t.Fatalf("falha ao desativar o2: %v", err)
	}
	if _, err := UpdateUser(ctx, db, o1.ID, nil, &inactive); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("esperava ErrLastOwner ao desativar último owner, obteve: %v", err)
	}
	if _, err := UpdateUser(ctx, db, o1.ID, &managerRole, nil); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("esperava ErrLastOwner ao rebaixar último owner, obteve: %v", err)
	}
	if err := DeleteUser(ctx, db, o1.ID); !errors.Is(err, ErrLastOwner) {
		t.Fatalf("esperava ErrLastOwner ao excluir último owner, obteve: %v", err)
	}

	// Reativa o2 e dispara duas exclusões concorrentes: exatamente uma deve passar e a outra falhar com ErrLastOwner.
	active := true
	if _, err := UpdateUser(ctx, db, o2.ID, nil, &active); err != nil {
		t.Fatalf("falha ao reativar o2: %v", err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, id := range []string{o1.ID, o2.ID} {
		wg.Add(1)
		go func(userID string) {
			defer wg.Done()
			<-start
			results <- DeleteUser(ctx, db, userID)
		}(id)
	}
	close(start)
	wg.Wait()
	close(results)

	success, lastOwner := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrLastOwner) {
			lastOwner++
		} else {
			t.Fatalf("erro inesperado na corrida: %v", err)
		}
	}
	if success != 1 || lastOwner != 1 {
		t.Fatalf("esperava 1 sucesso e 1 ErrLastOwner, obteve sucessos=%d lastOwner=%d", success, lastOwner)
	}
}

func TestSessionRevocationOnDeactivateResetDeleteAndReuseEmail(t *testing.T) {
	db := openAuthTestDB(t)
	ctx := context.Background()

	if _, err := CreateUser(ctx, db, "Owner", "owner@example.com", "owner-pass", RoleOwner); err != nil {
		t.Fatalf("CreateUser owner falhou: %v", err)
	}
	u, err := CreateUser(ctx, db, "Gestor", "gestor@example.com", "pass-1", RoleManager)
	if err != nil {
		t.Fatalf("CreateUser gestor falhou: %v", err)
	}

	// Desativar revoga sessão e impede login.
	tok1, _, err := CreateSession(ctx, db, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	inactive := false
	if _, err := UpdateUser(ctx, db, u.ID, nil, &inactive); err != nil {
		t.Fatal(err)
	}
	if _, err := GetSessionUser(ctx, db, tok1); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("esperava sessão revogada ao desativar, obteve: %v", err)
	}
	if _, err := Authenticate(ctx, db, u.Email, "pass-1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("esperava login recusado para inativo, obteve: %v", err)
	}

	// Reativar restaura acesso com a mesma senha.
	active := true
	if _, err := UpdateUser(ctx, db, u.ID, nil, &active); err != nil {
		t.Fatal(err)
	}
	if _, err := Authenticate(ctx, db, u.Email, "pass-1"); err != nil {
		t.Fatalf("esperava login aceito após reativação, obteve: %v", err)
	}

	// Redefinir senha revoga sessões existentes.
	tok2, _, err := CreateSession(ctx, db, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := ResetPassword(ctx, db, u.ID, "pass-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := GetSessionUser(ctx, db, tok2); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("esperava sessão revogada ao redefinir senha, obteve: %v", err)
	}
	if _, err := Authenticate(ctx, db, u.Email, "pass-1"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("esperava senha antiga recusada, obteve: %v", err)
	}
	if _, err := Authenticate(ctx, db, u.Email, "pass-2"); err != nil {
		t.Fatalf("esperava nova senha aceita, obteve: %v", err)
	}

	// Excluir definitivamente revoga sessões (cascade) e libera o e-mail.
	tok3, _, err := CreateSession(ctx, db, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := DeleteUser(ctx, db, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := GetSessionUser(ctx, db, tok3); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("esperava sessão revogada ao excluir, obteve: %v", err)
	}
	recreated, err := CreateUser(ctx, db, "Novo Gestor", "gestor@example.com", "pass-3", RoleManager)
	if err != nil {
		t.Fatalf("esperava reutilização de e-mail após exclusão, obteve: %v", err)
	}
	if recreated.ID == u.ID {
		t.Fatal("esperava novo ID ao recriar usuário com mesmo e-mail")
	}
}
