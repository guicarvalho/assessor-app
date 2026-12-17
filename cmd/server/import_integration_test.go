package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"assessor/internal/store"
)

func TestReplacementWarnsAboutRemovedAccount(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL ausente")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := t.Context()
	var database string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&database); err != nil || database != "assessor_test" {
		t.Fatal("teste exige banco assessor_test isolado")
	}
	date := "2020-01-02"
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM portfolio_snapshots WHERE data_base=$1)`, date).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("data do teste já existe; use banco descartável vazio")
	}
	err = store.Confirm(ctx, db, date, "initial", 0, false, []store.Position{{Institution: "BTG", Account: "A", AssetID: "A", Asset: "A", Class: "ações", Currency: "BRL", MarketValue: "100"}, {Institution: "XP", Account: "B", AssetID: "B", Asset: "B", Class: "ações", Currency: "BRL", MarketValue: "200"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	confirmedHash := "initial"
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2", date, confirmedHash)
	})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("arquivo", "carteira.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("data_base;instituicao;conta;ativo_id;ativo;classe;moeda;valor_mercado\n2020-01-02;BTG;A;A;A;ações;BRL;100\n"))
	_ = writer.Close()
	s := imports{db: db, pending: map[string]preview{}}
	req := httptest.NewRequest("POST", "/api/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	s.upload(w, req)
	if w.Code != 200 {
		t.Fatalf("preview: %d %s", w.Code, w.Body.String())
	}
	var got struct {
		Token       string   `json:"token"`
		Replacement bool     `json:"replacement"`
		Warnings    []string `json:"warnings"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Replacement || !strings.Contains(strings.Join(got.Warnings, " "), "XP / B") {
		t.Fatalf("aviso ausente: %s", w.Body.String())
	}
	confirm := httptest.NewRequest("POST", "/api/import/confirm", strings.NewReader(`{"replace":true}`))
	newHash := s.pending[got.Token].hash
	confirm.SetPathValue("token", got.Token)
	out := httptest.NewRecorder()
	s.action(out, confirm)
	if out.Code != 200 {
		t.Fatalf("confirmação: %d %s", out.Code, out.Body.String())
	}
	confirmedHash = newHash
	positions, _, err := store.Load(ctx, db, date)
	if err != nil || len(positions) != 1 || positions[0].Institution != "BTG" {
		t.Fatalf("posições: %+v erro: %v", positions, err)
	}
}
