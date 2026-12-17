package exchange

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLatest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.RawQuery, "dataHoraCotacao%20desc") {
			t.Errorf("ordenação PTAX inválida: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"value":[{"cotacaoVenda":5.10,"dataHoraCotacao":"2024-01-02 13:00:00.000"}]}`))
	}))
	defer server.Close()
	rate, err := (Client{HTTP: server.Client(), BaseURL: server.URL}).Latest(context.Background(), "USD", time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC))
	if err != nil || rate.Value == nil || *rate.Value != "5.10" || *rate.EffectiveDate != "2024-01-02" {
		t.Fatalf("rate=%+v err=%v", rate, err)
	}
}

func TestOlderThanThirtyDays(t *testing.T) {
	fixture, err := os.ReadFile("testdata/ptax.json")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write(fixture)
	}))
	defer server.Close()
	got, err := (Client{HTTP: server.Client(), BaseURL: server.URL}).Latest(context.Background(), "USD", time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC))
	if err != nil || got.EffectiveDate == nil || *got.EffectiveDate != "2024-01-05" {
		t.Fatalf("%+v %v", got, err)
	}
}
func TestUnlistedCurrency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "moeda desconhecida", 400) }))
	defer server.Close()
	got, err := (Client{HTTP: server.Client(), BaseURL: server.URL}).Latest(context.Background(), "ZZZ", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	if err == nil || got.Value != nil {
		t.Fatalf("%+v %v", got, err)
	}
}
