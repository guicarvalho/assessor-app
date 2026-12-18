package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestConcurrentFirstConfirmation(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != "assessor_test" {
		t.Fatal("banco assessor_test isolado obrigatório")
	}
	date := "2001-01-01"
	hash1, hash2 := testHash(t), testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash IN ($2,$3)`, date, hash1, hash2)
	positions := []Position{{Institution: "BTG", Account: "A", AssetID: "A", Asset: "Ativo", Class: "ações", Currency: "BRL", MarketValue: "100"}}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, hash := range []string{hash1, hash2} {
		wg.Add(1)
		go func(hash string) {
			defer wg.Done()
			<-start
			results <- Confirm(ctx, db, date, hash, 0, false, positions, nil)
		}(hash)
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("sucessos=%d conflitos=%d", success, conflict)
	}
}

func TestIdempotenceAndReplacement(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != "assessor_test" {
		t.Fatal("banco de teste isolado obrigatório")
	}
	date := "2001-01-02"
	hash1, hash2 := testHash(t), testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash IN ($2,$3)`, date, hash1, hash2)
	p := []Position{{Institution: "BTG", Account: "A", AssetID: "A", Asset: "Ativo", Class: "ações", Currency: "BRL", MarketValue: "100"}, {Institution: "XP", Account: "B", AssetID: "A", Asset: "Ativo", Class: "ações", Currency: "BRL", MarketValue: "200"}}
	if err := Confirm(ctx, db, date, hash1, 0, false, p, nil); err != nil {
		t.Fatal(err)
	}
	if err := Confirm(ctx, db, date, hash1, 1, false, p, nil); err != nil {
		t.Fatal(err)
	}
	if err := Confirm(ctx, db, date, hash2, 1, false, p[:1], nil); !errors.Is(err, ErrReplacement) {
		t.Fatalf("substituição sem aviso: %v", err)
	}
	if err := Confirm(ctx, db, date, hash2, 1, true, p[:1], nil); err != nil {
		t.Fatal(err)
	}
	got, _, err := Load(ctx, db, date)
	if err != nil || len(got) != 1 || got[0].Account != "A" {
		t.Fatalf("%v %v", got, err)
	}
}

func TestAppendPreservesOtherInstitutions(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL ausente")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, date := context.Background(), "2020-01-09"
	hash1, hash2 := testHash(t), testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash IN ($2,$3)`, date, hash1, hash2)
	btg := []Position{{Institution: "BTG", Account: "A", AssetID: "ITUB4", Asset: "Itaú", Class: "ações", Currency: "BRL", MarketValue: "100"}}
	xp := []Position{{Institution: "XP", Account: "B", AssetID: "AAPL", Asset: "Apple", Class: "stocks", Currency: "USD", MarketValue: "200"}}
	if err := Confirm(ctx, db, date, hash1, 0, false, btg, nil); err != nil {
		t.Fatal(err)
	}
	if err := Append(ctx, db, date, hash2, 1, xp, nil); err != nil {
		t.Fatal(err)
	}
	got, _, err := Load(ctx, db, date)
	if err != nil || len(got) != 2 {
		t.Fatalf("esperado 2 posições de bancos distintos, obtido %+v (err=%v)", got, err)
	}
}

func testHash(t *testing.T) string {
	t.Helper()
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b)
}
