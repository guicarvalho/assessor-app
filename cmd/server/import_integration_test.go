package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"assessor/internal/pdfimport"
	"assessor/internal/store"
)

func openTestDB(t *testing.T, date string) *sql.DB {
	t.Helper()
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
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM portfolio_snapshots WHERE data_base=$1)`, date).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("data do teste já existe; use banco descartável vazio")
	}
	return db
}

func newMultipartUploadRequest(t *testing.T, filename string, content []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("arquivo", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func TestReplacementWarnsAboutRemovedAccount(t *testing.T) {
	date := "2020-01-02"
	db := openTestDB(t, date)
	ctx := t.Context()
	err := store.Confirm(ctx, db, date, "initial", 0, false, []store.Position{{Institution: "BTG", Account: "A", AssetID: "A", Asset: "A", Class: "ações", Currency: "BRL", MarketValue: "100"}, {Institution: "XP", Account: "B", AssetID: "B", Asset: "B", Class: "ações", Currency: "BRL", MarketValue: "200"}}, nil)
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

func TestPDFImportPreviewConfirmAndFailurePreservesData(t *testing.T) {
	date := "2020-01-03"
	db := openTestDB(t, date)
	ctx := t.Context()

	err := store.Confirm(ctx, db, date, "initial-pdf", 0, false, []store.Position{
		{Institution: "BTG", Account: "A", AssetID: "PETR4", Asset: "Petrobras", Class: "ações", Currency: "BRL", MarketValue: "100"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	confirmedHash := "initial-pdf"
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2", date, confirmedHash)
	})

	s := imports{
		db:      db,
		pending: map[string]preview{},
		extractPDF: func(ctx context.Context, filename string, pdfData []byte) ([][]string, error) {
			return nil, pdfimport.ErrUnreadablePDF
		},
	}

	// 1. Falha na extração de PDF não gera prévia nem altera dados já salvos.
	failReq := newMultipartUploadRequest(t, "carteira.pdf", []byte("%PDF-1.4\ninvalid"))
	failW := httptest.NewRecorder()
	s.upload(failW, failReq)
	if failW.Code != http.StatusUnprocessableEntity {
		t.Fatalf("esperado 422 na falha de extração, obtido %d: %s", failW.Code, failW.Body.String())
	}
	if len(s.pending) != 0 {
		t.Fatalf("nenhuma prévia deveria ser criada em falha, obtido %d", len(s.pending))
	}
	positions, _, err := store.Load(ctx, db, date)
	if err != nil || len(positions) != 1 || positions[0].Institution != "BTG" || positions[0].AssetID != "PETR4" {
		t.Fatalf("dados salvos não deveriam ser alterados após falha: %+v erro: %v", positions, err)
	}

	// 2. Upload de PDF válido gera prévia e confirmação persiste/substitui a carteira da data_base.
	s.extractPDF = func(ctx context.Context, filename string, pdfData []byte) ([][]string, error) {
		return [][]string{
			{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado", "emissor", "pais", "quantidade", "preco_medio"},
			{date, "XP", "B", "VALE3", "Vale", "ações", "BRL", "250,00", "", "", "", ""},
		}, nil
	}
	okReq := newMultipartUploadRequest(t, "carteira.pdf", []byte("%PDF-1.4\nvalid"))
	okW := httptest.NewRecorder()
	s.upload(okW, okReq)
	if okW.Code != http.StatusOK {
		t.Fatalf("preview pdf: %d %s", okW.Code, okW.Body.String())
	}
	var got struct {
		Token       string              `json:"token"`
		Replacement bool                `json:"replacement"`
		Errors      []string            `json:"errors"`
		Rows        []map[string]string `json:"rows"`
	}
	if err := json.Unmarshal(okW.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Token == "" || !got.Replacement || len(got.Errors) != 0 || len(got.Rows) != 1 {
		t.Fatalf("prévia inesperada: %s", okW.Body.String())
	}

	confirmReq := httptest.NewRequest(http.MethodPost, "/api/import/confirm", strings.NewReader(`{"replace":true}`))
	newHash := s.pending[got.Token].hash
	confirmReq.SetPathValue("token", got.Token)
	confirmW := httptest.NewRecorder()
	s.action(confirmW, confirmReq)
	if confirmW.Code != http.StatusOK {
		t.Fatalf("confirmação pdf: %d %s", confirmW.Code, confirmW.Body.String())
	}
	confirmedHash = newHash

	positions, _, err = store.Load(ctx, db, date)
	if err != nil || len(positions) != 1 || positions[0].Institution != "XP" || positions[0].AssetID != "VALE3" || positions[0].MarketValue != "250.00" {
		t.Fatalf("posições após confirmação pdf: %+v erro: %v", positions, err)
	}
}
