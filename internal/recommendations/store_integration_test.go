package recommendations

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"assessor/internal/auth"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func openRecommendationsTestDB(t *testing.T) *sql.DB {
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
	if _, err := db.ExecContext(ctx, `TRUNCATE TABLE recommendation_items, recommendations, user_sessions, users`); err != nil {
		t.Fatalf("falha ao limpar tabelas de teste: %v", err)
	}
	return db
}

func TestStoreLifecycleOrderingAndAuthorPreservation(t *testing.T) {
	db := openRecommendationsTestDB(t)
	ctx := context.Background()

	owner, err := auth.CreateUser(ctx, db, "Proprietário", "owner@example.com", "senha123", auth.RoleOwner)
	if err != nil {
		t.Fatalf("CreateUser owner: %v", err)
	}
	manager, err := auth.CreateUser(ctx, db, "Gestor", "gestor@example.com", "senha123", auth.RoleManager)
	if err != nil {
		t.Fatalf("CreateUser manager: %v", err)
	}

	s := NewSQLStore(db)

	older, err := s.Create(ctx, CreateInput{
		RecommendedDate: "2026-12-10",
		Notes:           "Mais antiga",
		Items: []ItemInput{
			{Operation: OperationBuy, AssetClass: "ações", Asset: "PETR4", TargetType: TargetAmount, AmountBRL: strPtr("5000.00")},
		},
	}, owner.ID, owner.Name)
	if err != nil {
		t.Fatalf("Create older: %v", err)
	}

	rec1, err := s.Create(ctx, CreateInput{
		RecommendedDate: "2026-12-19",
		Notes:           "Troca de FII logístico por tijolo",
		Items: []ItemInput{
			{Operation: OperationSell, AssetClass: "FIIs", Asset: "XPLG11", TargetType: TargetTotal, AmountBRL: nil},
			{Operation: OperationBuy, AssetClass: "FIIs", Asset: "IMBB11", TargetType: TargetAmount, AmountBRL: strPtr("18500.00")},
		},
	}, manager.ID, manager.Name)
	if err != nil {
		t.Fatalf("Create rec1: %v", err)
	}

	if rec1.Status != StatusPending {
		t.Fatalf("status = %q, want %q", rec1.Status, StatusPending)
	}
	if len(rec1.Items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(rec1.Items))
	}
	if rec1.Items[0].Asset != "XPLG11" || rec1.Items[0].TargetType != TargetTotal || rec1.Items[0].AmountBRL != nil {
		t.Fatalf("item[0] = %+v", rec1.Items[0])
	}
	if rec1.Items[1].Asset != "IMBB11" || rec1.Items[1].TargetType != TargetAmount || rec1.Items[1].AmountBRL == nil || *rec1.Items[1].AmountBRL != "18500.00" {
		t.Fatalf("item[1] = %+v", rec1.Items[1])
	}

	// Listagem cronológica (recommended_date DESC, created_at DESC, id DESC)
	all, err := s.List(ctx, "")
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	if len(all) != 2 || all[0].ID != rec1.ID || all[1].ID != older.ID {
		t.Fatalf("unexpected ordering: %+v", all)
	}

	// Atualização de status e filtro
	updated, err := s.UpdateStatus(ctx, rec1.ID, StatusExecuted)
	if err != nil {
		t.Fatalf("UpdateStatus: %v", err)
	}
	if updated.Status != StatusExecuted {
		t.Fatalf("updated.Status = %q, want %q", updated.Status, StatusExecuted)
	}
	if updated.UpdatedAt.Before(rec1.UpdatedAt) {
		t.Fatalf("updated_at went backwards: %v < %v", updated.UpdatedAt, rec1.UpdatedAt)
	}

	executed, err := s.List(ctx, StatusExecuted)
	if err != nil {
		t.Fatalf("List executed: %v", err)
	}
	if len(executed) != 1 || executed[0].ID != rec1.ID {
		t.Fatalf("executed filter unexpected: %+v", executed)
	}

	pending, err := s.List(ctx, StatusPending)
	if err != nil {
		t.Fatalf("List pending: %v", err)
	}
	if len(pending) != 1 || pending[0].ID != older.ID {
		t.Fatalf("pending filter unexpected: %+v", pending)
	}

	// Exclusão do usuário autor preserva a recomendação e o snapshot created_by_name
	if err := auth.DeleteUser(ctx, db, manager.ID); err != nil {
		t.Fatalf("DeleteUser manager: %v", err)
	}
	afterUserDel, err := s.List(ctx, StatusExecuted)
	if err != nil {
		t.Fatalf("List after DeleteUser: %v", err)
	}
	if len(afterUserDel) != 1 || afterUserDel[0].CreatedByName != "Gestor" {
		t.Fatalf("author snapshot not preserved: %+v", afterUserDel)
	}

	// Exclusão da recomendação remove itens em cascata
	if err := s.Delete(ctx, rec1.ID); err != nil {
		t.Fatalf("Delete rec1: %v", err)
	}
	var itemCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM recommendation_items WHERE recommendation_id = $1`, rec1.ID).Scan(&itemCount); err != nil {
		t.Fatalf("count items: %v", err)
	}
	if itemCount != 0 {
		t.Fatalf("expected cascade delete of items, got %d", itemCount)
	}
	if err := s.Delete(ctx, rec1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second Delete err = %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateStatus(ctx, rec1.ID, StatusDiscarded); !errors.Is(err, ErrNotFound) {
		t.Fatalf("UpdateStatus deleted err = %v, want ErrNotFound", err)
	}
	if _, err := s.UpdateStatus(ctx, "not-a-uuid", StatusDiscarded); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("UpdateStatus invalid uuid err = %v, want ErrInvalidInput", err)
	}
}
