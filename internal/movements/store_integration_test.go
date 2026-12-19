package movements

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func openMovementsTestDB(t *testing.T) *sql.DB {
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
	if _, err := db.ExecContext(ctx, `TRUNCATE TABLE b3_movements`); err != nil {
		t.Fatalf("falha ao limpar b3_movements: %v", err)
	}
	return db
}

func mustBuildMovement(t *testing.T, row RawRow) Movement {
	t.Helper()
	m, ok, err := BuildMovement(row)
	if err != nil {
		t.Fatalf("BuildMovement(%+v) erro inesperado: %v", row, err)
	}
	if !ok {
		t.Fatalf("BuildMovement(%+v) não suportada", row)
	}
	return m
}

func TestStoreInsertIdempotencyFiltersAndPortfolioIsolation(t *testing.T) {
	db := openMovementsTestDB(t)
	ctx := context.Background()
	s := NewSQLStore(db)

	var snapBefore, posBefore int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM portfolio_snapshots`).Scan(&snapBefore); err != nil {
		t.Fatalf("count portfolio_snapshots before: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM portfolio_positions`).Scan(&posBefore); err != nil {
		t.Fatalf("count portfolio_positions before: %v", err)
	}

	mBuy := mustBuildMovement(t, RawRow{
		Date:           "10/03/2026",
		Direction:      "Credito",
		MovementType:   "Transferência - Liquidação",
		Product:        "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
		Institution:    "XP INVESTIMENTOS CCTVM S/A",
		Quantity:       "100",
		UnitPrice:      "35,50",
		OperationValue: "3.550,00",
	})
	mDiv1 := mustBuildMovement(t, RawRow{
		Date:           "15/03/2026",
		Direction:      "Credito",
		MovementType:   "Dividendo",
		Product:        "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
		Institution:    "XP INVESTIMENTOS CCTVM S/A",
		Quantity:       "100",
		UnitPrice:      "-",
		OperationValue: "125,00",
	})
	mYield := mustBuildMovement(t, RawRow{
		Date:           "20/03/2026",
		Direction:      "Credito",
		MovementType:   "Rendimento",
		Product:        "HGLG11 - CSHG LOGISTICA FII",
		Institution:    "NU INVEST CORRETORA",
		Quantity:       "10",
		UnitPrice:      "1,10",
		OperationValue: "11,00",
	})
	mSell := mustBuildMovement(t, RawRow{
		Date:           "25/03/2026",
		Direction:      "Debito",
		MovementType:   "Transferência - Liquidação",
		Product:        "VALE3 - VALE S.A.",
		Institution:    "XP INVESTIMENTOS CCTVM S/A",
		Quantity:       "50",
		UnitPrice:      "60,00",
		OperationValue: "3.000,00",
	})

	// Inserção inicial em lote.
	inserted, err := s.InsertBatch(ctx, []Movement{mBuy, mDiv1, mYield})
	if err != nil {
		t.Fatalf("InsertBatch inicial: %v", err)
	}
	if inserted != 3 {
		t.Fatalf("inserted = %d, want 3", inserted)
	}

	// FindExistingHashes identifica corretamente existentes vs. novos.
	existing, err := s.FindExistingHashes(ctx, []string{mBuy.NaturalKeyHash, mDiv1.NaturalKeyHash, mSell.NaturalKeyHash})
	if err != nil {
		t.Fatalf("FindExistingHashes: %v", err)
	}
	if !existing[mBuy.NaturalKeyHash] || !existing[mDiv1.NaturalKeyHash] || existing[mSell.NaturalKeyHash] {
		t.Fatalf("FindExistingHashes inesperado: %+v", existing)
	}

	// Reimportação com período sobreposto deve ignorar duplicatas e inserir apenas mSell.
	inserted2, err := s.InsertBatch(ctx, []Movement{mBuy, mDiv1, mYield, mSell})
	if err != nil {
		t.Fatalf("InsertBatch reimportação: %v", err)
	}
	if inserted2 != 1 {
		t.Fatalf("reimport inserted = %d, want 1", inserted2)
	}

	// Ordenação explícita: movement_date DESC, id DESC.
	all, err := s.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	if len(all.Movements) != 4 {
		t.Fatalf("len(movements) = %d, want 4", len(all.Movements))
	}
	wantDates := []string{"2026-03-25", "2026-03-20", "2026-03-15", "2026-03-10"}
	for i, d := range wantDates {
		if all.Movements[i].MovementDate != d {
			t.Fatalf("movements[%d].MovementDate = %q, want %q", i, all.Movements[i].MovementDate, d)
		}
	}
	if all.IncomeTotalBRL != "136.00" {
		t.Fatalf("all.IncomeTotalBRL = %q, want 136.00", all.IncomeTotalBRL)
	}
	if all.Movements[2].UnitPrice != nil {
		t.Fatalf("mDiv1 UnitPrice esperado nil, obteve %v", *all.Movements[2].UnitPrice)
	}

	// Tickers distintos vêm da tabela completa e ordenados.
	wantTickers := []string{"HGLG11", "PETR4", "VALE3"}
	if len(all.Tickers) != len(wantTickers) {
		t.Fatalf("tickers = %v, want %v", all.Tickers, wantTickers)
	}
	for i, tk := range wantTickers {
		if all.Tickers[i] != tk {
			t.Fatalf("tickers[%d] = %q, want %q", i, all.Tickers[i], tk)
		}
	}

	// Filtros combinados: período + tipo + ativo (case-insensitive).
	filtered, err := s.List(ctx, ListFilter{
		From:  "2026-03-12",
		To:    "2026-03-22",
		Type:  string(EventIncome),
		Asset: "petroleo",
	})
	if err != nil {
		t.Fatalf("List filtered: %v", err)
	}
	if len(filtered.Movements) != 1 || filtered.Movements[0].Ticker != "PETR4" {
		t.Fatalf("filtered.Movements inesperado: %+v", filtered.Movements)
	}
	if filtered.IncomeTotalBRL != "125.00" {
		t.Fatalf("filtered.IncomeTotalBRL = %q, want 125.00", filtered.IncomeTotalBRL)
	}
	// Tickers continuam refletindo a tabela completa.
	if len(filtered.Tickers) != 3 {
		t.Fatalf("filtered.Tickers deveria conter todos os 3 tickers, obteve %v", filtered.Tickers)
	}

	// Sem proventos no recorte -> income_total_brl = "0.00".
	onlyBuy, err := s.List(ctx, ListFilter{Type: string(EventBuy)})
	if err != nil {
		t.Fatalf("List buy: %v", err)
	}
	if len(onlyBuy.Movements) != 1 || onlyBuy.IncomeTotalBRL != "0.00" {
		t.Fatalf("onlyBuy inesperado: %+v", onlyBuy)
	}

	// Filtros inválidos retornam ErrInvalidInput.
	if _, err := s.List(ctx, ListFilter{From: "2026-03-20", To: "2026-03-10"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("from > to err = %v, want ErrInvalidInput", err)
	}
	if _, err := s.List(ctx, ListFilter{Type: "invalid"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("type inválido err = %v, want ErrInvalidInput", err)
	}

	// Garante que portfolio_snapshots e portfolio_positions permanecem intocadas.
	var snapAfter, posAfter int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM portfolio_snapshots`).Scan(&snapAfter); err != nil {
		t.Fatalf("count portfolio_snapshots after: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM portfolio_positions`).Scan(&posAfter); err != nil {
		t.Fatalf("count portfolio_positions after: %v", err)
	}
	if snapAfter != snapBefore || posAfter != posBefore {
		t.Fatalf("tabelas de portfolio foram alteradas: snapshots %d->%d positions %d->%d", snapBefore, snapAfter, posBefore, posAfter)
	}
}
