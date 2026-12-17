package portfolio

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sync/atomic"
	"testing"

	"assessor/internal/exchange"
	"assessor/internal/store"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestHistoricalPortfolioIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var database string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&database); err != nil || database != "assessor_test" {
		t.Fatal("teste exige banco assessor_test isolado")
	}
	date := "2000-01-01"
	hash := testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2`, date, hash)
	rate, day := "1", "2000-01-01"
	positions := []store.Position{{Institution: "BTG", Account: "A", AssetID: "AAA", Asset: "Ação", Class: "ações", Currency: "BRL", MarketValue: "300"}, {Institution: "XP", Account: "B", AssetID: "AAA", Asset: "Ação", Class: "ações", Currency: "BRL", MarketValue: "200"}, {Institution: "XP", Account: "B", AssetID: "BBB", Asset: "FII", Class: "FIIs", Currency: "BRL", MarketValue: "500"}}
	if err := store.Confirm(ctx, db, date, hash, 0, false, positions, []store.Rate{{Currency: "BRL", Source: "BRL", Value: &rate, EffectiveDate: &day}}); err != nil {
		t.Fatal(err)
	}
	got, err := Read(ctx, db, date, exchange.Client{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Data == nil || got.Data.TotalBRL == nil || *got.Data.TotalBRL != "1000.00" || len(got.Data.Positions) != 2 {
		t.Fatalf("resultado: %+v", got)
	}
	server := httptest.NewServer(MCPHandler(db))
	defer server.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	response, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_summary", Arguments: map[string]any{"date": date}})
	if err != nil || response.StructuredContent == nil {
		t.Fatalf("MCP: %+v %v", response, err)
	}
	first, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"date": date, "limit": 1}})
	if err != nil {
		t.Fatal(err)
	}
	content, ok := first.StructuredContent.(map[string]any)
	if !ok {
		t.Fatalf("conteúdo %T", first.StructuredContent)
	}
	page, ok := content["data"].(map[string]any)
	if !ok {
		t.Fatalf("página %v", content)
	}
	token, ok := page["next_cursor"].(string)
	if !ok || token == "" {
		t.Fatalf("cursor %v", page)
	}
	second, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"date": date, "limit": 1, "cursor": token}})
	if err != nil || second.StructuredContent == nil {
		t.Fatalf("página seguinte: %v", err)
	}
	again, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"date": date, "limit": 1}})
	if err != nil {
		t.Fatal(err)
	}
	cursor := again.StructuredContent.(map[string]any)["data"].(map[string]any)["next_cursor"].(string)
	if _, err := db.ExecContext(ctx, `UPDATE portfolio_snapshots SET version=version+1 WHERE data_base=$1`, date); err != nil {
		t.Fatal(err)
	}
	_, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"date": date, "limit": 1, "cursor": cursor}})
	if err == nil {
		t.Fatal("cursor antigo deveria ser rejeitado")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/portfolio?date="+date, nil)
	rec := httptest.NewRecorder()
	Handler(db).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP %d", rec.Code)
	}
	var dashboard map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dashboard, response.StructuredContent) {
		t.Fatalf("dashboard e MCP divergem: %v / %v", dashboard, response.StructuredContent)
	}
	later := "2000-01-03"
	laterHash := testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2`, later, laterHash)
	if err := store.Confirm(ctx, db, later, laterHash, 0, false, positions[2:], []store.Rate{{Currency: "BRL", Source: "BRL", Value: &rate, EffectiveDate: &day}}); err != nil {
		t.Fatal(err)
	}
	old, err := Read(ctx, db, date, exchange.Client{})
	if err != nil || old.Data.TotalBRL == nil || *old.Data.TotalBRL != "1000.00" {
		t.Fatalf("histórico após nova base: %+v %v", old, err)
	}
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range tools.Tools {
		names[tool.Name] = true
	}
	if len(names) != 3 || !names["portfolio_summary"] || !names["portfolio_positions"] || !names["portfolio_asset"] {
		t.Fatalf("ferramentas inesperadas: %v", names)
	}
	asset, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_asset", Arguments: map[string]any{"date": date, "asset_id": "AAA"}})
	if err != nil {
		t.Fatal(err)
	}
	assetData := asset.StructuredContent.(map[string]any)["data"]
	dashboardPositions := dashboard["data"].(map[string]any)["positions"].([]any)
	if !reflect.DeepEqual(assetData, dashboardPositions[0]) {
		t.Fatalf("detalhe MCP diverge do dashboard")
	}
	firstPositions := first.StructuredContent.(map[string]any)["data"].(map[string]any)["items"].([]any)
	secondPositions := second.StructuredContent.(map[string]any)["data"].(map[string]any)["items"].([]any)
	if !reflect.DeepEqual(append(firstPositions, secondPositions...), dashboardPositions) {
		t.Fatal("paginação diverge do dashboard")
	}
	found := false
	for _, g := range got.Data.Groups {
		if g.Dimension == "classe" && g.Label == "ações" && g.Percent != nil && *g.Percent == "50.00" {
			found = true
		}
	}
	if !found {
		t.Fatalf("grupos: %+v", got.Data.Groups)
	}

}

func TestCurrencyViewsIntegration(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não configurada")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != "assessor_test" {
		t.Fatal("banco de teste isolado obrigatório")
	}
	date := "2099-01-02"
	hash := testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2`, date, hash)
	rate, day := "5", "2099-01-02"
	positions := []store.Position{{Institution: "XP", Account: "A", AssetID: "USD1", Asset: "ETF", Class: "ETFs", Currency: "USD", MarketValue: "100"}}
	if err := store.Confirm(ctx, db, date, hash, 0, false, positions, []store.Rate{{Currency: "USD", Source: "PTAX", Value: &rate, EffectiveDate: &day}}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"value":[{"cotacaoVenda":5.10,"dataHoraCotacao":"2024-01-02 13:00:00.000"}]}`))
	}))
	defer server.Close()
	client := exchange.Client{HTTP: server.Client(), BaseURL: server.URL}
	historical, err := Read(ctx, db, date, client)
	if err != nil || historical.Data.TotalBRL == nil || *historical.Data.TotalBRL != "500.00" {
		t.Fatalf("histórico: %+v %v", historical, err)
	}
	current, err := Read(ctx, db, "", client)
	if err != nil || current.Data.TotalBRL == nil || *current.Data.TotalBRL != "510.00" {
		t.Fatalf("atual: %+v %v", current, err)
	}
	stale := false
	for _, w := range current.Warnings {
		if w.Code == "rate_stale" {
			stale = true
		}
	}
	if !stale {
		t.Fatal("aviso de taxa defasada ausente")
	}
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "indisponível", 503) }))
	defer unavailable.Close()
	partial, err := Read(ctx, db, "", exchange.Client{HTTP: unavailable.Client(), BaseURL: unavailable.URL})
	if err != nil || partial.Data.Complete || partial.Data.TotalBRL != nil || partial.Data.KnownSubtotalBRL != "0.00" {
		t.Fatalf("parcial: %+v %v", partial, err)
	}
}

func TestMixedCurrenciesAndFrozenCurrentPages(t *testing.T) {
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
		t.Fatal("banco isolado obrigatório")
	}
	date := "2099-01-03"
	hash := testHash(t)
	defer db.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1 AND content_hash=$2`, date, hash)
	one, five, day := "1", "5", "2000-01-01"
	positions := []store.Position{{Institution: "BTG", Account: "A", AssetID: "A", Asset: "Ativo", Class: "ações", Currency: "BRL", MarketValue: "100"}, {Institution: "XP", Account: "B", AssetID: "A", Asset: "Ativo", Class: "ações", Currency: "USD", MarketValue: "100"}, {Institution: "XP", Account: "B", AssetID: "B", Asset: "Outro", Class: "ações", Currency: "USD", MarketValue: "100"}}
	rates := []store.Rate{{Currency: "BRL", Source: "BRL", Value: &one, EffectiveDate: &day}, {Currency: "USD", Source: "PTAX", Value: &five, EffectiveDate: &day}}
	if err := store.Confirm(ctx, db, date, hash, 0, false, positions, rates); err != nil {
		t.Fatal(err)
	}
	var rate atomic.Int64
	rate.Store(5)
	ptax := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"value":[{"cotacaoVenda":%d,"dataHoraCotacao":"2024-01-02 13:00:00"}]}`, rate.Load())
	}))
	defer ptax.Close()
	client := exchange.Client{HTTP: ptax.Client(), BaseURL: ptax.URL}
	got, err := Read(ctx, db, date, client)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Data.Positions[0].OriginalValues) != 2 || *got.Data.Positions[0].ValueBRL != "600.00" {
		t.Fatalf("moedas: %+v", got.Data.Positions[0])
	}
	found := false
	for _, g := range got.Data.Groups {
		if g.Dimension == "emissor" && g.Label == "Não informado" {
			found = true
		}
	}
	if !found {
		t.Fatal("agrupamento não informado ausente")
	}
	server := httptest.NewServer(MCPHandlerWithClient(db, client))
	defer server.Close()
	mcpClient := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := mcpClient.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: server.URL, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	first, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"limit": 1}})
	if err != nil {
		t.Fatal(err)
	}
	data := first.StructuredContent.(map[string]any)["data"].(map[string]any)
	token := data["next_cursor"].(string)
	rate.Store(10)
	second, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "portfolio_positions", Arguments: map[string]any{"limit": 1, "cursor": token}})
	if err != nil {
		t.Fatal(err)
	}
	next := second.StructuredContent.(map[string]any)["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if next["value_brl"] != "500.00" {
		t.Fatalf("taxa mudou entre páginas: %v", next)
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
