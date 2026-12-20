package pdfimport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExtractSuccessAndEndpointResolution(t *testing.T) {
	canonicalHeader := []string{
		"data_base", "instituicao", "conta", "ativo_id", "ativo",
		"classe", "moeda", "valor_mercado", "emissor", "pais",
		"quantidade", "preco_medio",
	}
	pdfBytes := []byte("%PDF-1.4 fake portfolio content")
	expectedFileData := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdfBytes)

	tests := []struct {
		name      string
		basePath  string
		wantPath  string
	}{
		{name: "base without v1", basePath: "", wantPath: "/v1/chat/completions"},
		{name: "base with trailing slash", basePath: "/", wantPath: "/v1/chat/completions"},
		{name: "base ending in /v1", basePath: "/v1", wantPath: "/v1/chat/completions"},
		{name: "base ending in /v1/", basePath: "/v1/", wantPath: "/v1/chat/completions"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if r.URL.Path != tc.wantPath {
					t.Errorf("expected path %q, got %q", tc.wantPath, r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer test-api-key" {
					t.Errorf("expected Authorization header 'Bearer test-api-key', got %q", got)
				}
				if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
					t.Errorf("expected Content-Type application/json, got %q", got)
				}

				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read body: %v", err)
				}
				var req map[string]any
				if err := json.Unmarshal(body, &req); err != nil {
					t.Fatalf("unmarshal request: %v", err)
				}

				if req["model"] != "test-model" {
					t.Errorf("expected model test-model, got %v", req["model"])
				}
				temp, ok := req["temperature"].(float64)
				if !ok || temp != 0 {
					t.Errorf("expected temperature 0, got %v (present=%v)", req["temperature"], ok)
				}
				respFmt, _ := req["response_format"].(map[string]any)
				if respFmt["type"] != "json_object" {
					t.Errorf("expected response_format.type=json_object, got %v", respFmt)
				}

				msgs, ok := req["messages"].([]any)
				if !ok || len(msgs) != 2 {
					t.Fatalf("expected 2 messages, got %v", req["messages"])
				}
				sysMsg := msgs[0].(map[string]any)
				if sysMsg["role"] != "system" {
					t.Errorf("expected first message role=system, got %v", sysMsg["role"])
				}
				if s, ok := sysMsg["content"].(string); !ok || strings.TrimSpace(s) == "" {
					t.Errorf("expected non-empty system content string, got %v", sysMsg["content"])
				}

				userMsg := msgs[1].(map[string]any)
				if userMsg["role"] != "user" {
					t.Errorf("expected second message role=user, got %v", userMsg["role"])
				}
				contentArr, ok := userMsg["content"].([]any)
				if !ok || len(contentArr) != 2 {
					t.Fatalf("expected user content array with 2 items, got %v", userMsg["content"])
				}
				filePart := contentArr[0].(map[string]any)
				if filePart["type"] != "file" {
					t.Errorf("expected first user content part type=file, got %v", filePart["type"])
				}
				fileObj := filePart["file"].(map[string]any)
				if fileObj["filename"] != "carteira.pdf" {
					t.Errorf("expected filename carteira.pdf, got %v", fileObj["filename"])
				}
				if fileObj["file_data"] != expectedFileData {
					t.Errorf("unexpected file_data: got %v", fileObj["file_data"])
				}
				textPart := contentArr[1].(map[string]any)
				if textPart["type"] != "text" {
					t.Errorf("expected second user content part type=text, got %v", textPart["type"])
				}
				if s, ok := textPart["text"].(string); !ok || strings.TrimSpace(s) == "" {
					t.Errorf("expected non-empty text part, got %v", textPart["text"])
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
					"choices": [{
						"message": {
							"content": "{\"positions\":[{\"data_base\":\"2026-03-31\",\"instituicao\":\"XP\",\"conta\":\"12345\",\"ativo_id\":\"PETR4\",\"ativo\":\"Petrobras PN\",\"classe\":\"ações\",\"moeda\":\"BRL\",\"valor_mercado\":\"1500,50\",\"emissor\":\"Petrobras\",\"pais\":\"BR\",\"quantidade\":\"50\",\"preco_medio\":\"30,01\"}]}"
						}
					}]
				}`))
			}))
			defer server.Close()

			client := Client{
				HTTP:    server.Client(),
				BaseURL: server.URL + tc.basePath,
				APIKey:  "test-api-key",
				Model:   "test-model",
			}
			rows, err := client.Extract(context.Background(), "carteira.pdf", pdfBytes)
			if err != nil {
				t.Fatalf("Extract returned error: %v", err)
			}
			if len(rows) != 2 {
				t.Fatalf("expected 2 rows (header + 1 position), got %d", len(rows))
			}
			if !reflect.DeepEqual(rows[0], canonicalHeader) {
				t.Errorf("header mismatch:\n got: %v\nwant: %v", rows[0], canonicalHeader)
			}
			wantRow := []string{
				"2026-03-31", "XP", "12345", "PETR4", "Petrobras PN",
				"ações", "BRL", "1500,50", "Petrobras", "BR", "50", "30,01",
			}
			if !reflect.DeepEqual(rows[1], wantRow) {
				t.Errorf("row mismatch:\n got: %v\nwant: %v", rows[1], wantRow)
			}
		})
	}
}

func TestExtractEmptyPositionsOrUnreadablePDF(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"positions\":[]}"}}]}`))
	}))
	defer server.Close()

	client := Client{
		HTTP:    server.Client(),
		BaseURL: server.URL,
		APIKey:  "test-api-key",
		Model:   "test-model",
	}

	_, err := client.Extract(context.Background(), "vazio.pdf", []byte("%PDF-1.4 empty"))
	if !errors.Is(err, ErrUnreadablePDF) {
		t.Fatalf("expected ErrUnreadablePDF for empty positions, got %v", err)
	}

	_, err = client.Extract(context.Background(), "vazio.pdf", nil)
	if !errors.Is(err, ErrUnreadablePDF) {
		t.Fatalf("expected ErrUnreadablePDF for empty pdf bytes, got %v", err)
	}
}

func TestExtractUpstreamErrors(t *testing.T) {
	t.Run("non-2xx status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "upstream failure", http.StatusBadGateway)
		}))
		defer server.Close()

		client := Client{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("invalid outer JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer server.Close()

		client := Client{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("invalid inner content JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not-json"}}]}`))
		}))
		defer server.Close()

		client := Client{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("network error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		server.Close()

		client := Client{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(150 * time.Millisecond)
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}))
		defer server.Close()

		client := Client{
			HTTP:    &http.Client{Timeout: 20 * time.Millisecond},
			BaseURL: server.URL,
			APIKey:  "k",
			Model:   "m",
		}
		_, err := client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream on timeout, got %v", err)
		}
	})
}

func TestExtractMissingConfigSkipsNetwork(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cases := []struct {
		name   string
		client Client
	}{
		{name: "missing api key", client: Client{HTTP: server.Client(), BaseURL: server.URL, Model: "m"}},
		{name: "missing model", client: Client{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k"}},
		{name: "missing base url", client: Client{HTTP: server.Client(), APIKey: "k", Model: "m"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			_, err := tc.client.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
			if !errors.Is(err, ErrMissingConfig) {
				t.Fatalf("expected ErrMissingConfig, got %v", err)
			}
			if called {
				t.Fatal("expected network not to be called when config is missing")
			}
		})
	}
}

func TestNewClientFromEnv(t *testing.T) {
	t.Setenv("EXPERIENTIALLABS_API_KEY", "env-key")
	t.Setenv("EXPERIENTIALLABS_MODEL", "env-model")
	t.Setenv("EXPERIENTIALLABS_BASE_URL", "https://api.experientiallabs.ai")

	c := NewClientFromEnv()
	if c.APIKey != "env-key" || c.Model != "env-model" || c.BaseURL != "https://api.experientiallabs.ai" {
		t.Fatalf("unexpected client from env: %+v", c)
	}
	if c.HTTP == nil || c.HTTP.Timeout == 0 {
		t.Fatalf("expected non-nil HTTP client with timeout, got %+v", c.HTTP)
	}
}

func TestExtractConsolidatesDuplicateAssetInSameAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices": [{
				"message": {
					"content": "{\"positions\":[{\"data_base\":\"2026-02-28\",\"instituicao\":\"Avenue\",\"conta\":\"380253498\",\"ativo_id\":\"HYG\",\"ativo\":\"iShares iBoxx USD High Yield Corporate Bond ETF\",\"classe\":\"ETFs internacionais\",\"moeda\":\"USD\",\"valor_mercado\":\"1856,56\",\"emissor\":\"\",\"pais\":\"US\",\"quantidade\":\"23\",\"preco_medio\":\"80,72\"},{\"data_base\":\"2026-02-28\",\"instituicao\":\"Avenue\",\"conta\":\"380253498\",\"ativo_id\":\"VNQ\",\"ativo\":\"Vanguard Real Estate Index Fund ETF\",\"classe\":\"ETFs internacionais\",\"moeda\":\"USD\",\"valor_mercado\":\"1531,04\",\"emissor\":\"\",\"pais\":\"US\",\"quantidade\":\"16\",\"preco_medio\":\"95,69\"},{\"data_base\":\"2026-02-28\",\"instituicao\":\"Avenue\",\"conta\":\"380253498\",\"ativo_id\":\"HYG\",\"ativo\":\"iShares iBoxx USD High Yield Corporate Bond ETF\",\"classe\":\"ETFs internacionais\",\"moeda\":\"USD\",\"valor_mercado\":\"38,62\",\"emissor\":\"iShares\",\"pais\":\"US\",\"quantidade\":\"0,4784\",\"preco_medio\":\"80,72\"}]}"
				}
			}]
		}`))
	}))
	defer server.Close()

	client := Client{
		HTTP:    server.Client(),
		BaseURL: server.URL,
		APIKey:  "test-api-key",
		Model:   "test-model",
	}
	rows, err := client.Extract(context.Background(), "Stmt_20260228.pdf", []byte("%PDF-1.4 avenue"))
	if err != nil {
		t.Fatalf("Extract returned error: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("expected 3 rows (header + 2 consolidated positions), got %d: %+v", len(rows), rows)
	}
	wantHYG := []string{
		"2026-02-28", "Avenue", "380253498", "HYG", "iShares iBoxx USD High Yield Corporate Bond ETF",
		"ETFs internacionais", "USD", "1895,18", "iShares", "US", "23,4784", "80,72",
	}
	if !reflect.DeepEqual(rows[1], wantHYG) {
		t.Errorf("consolidated HYG mismatch:\n got: %v\nwant: %v", rows[1], wantHYG)
	}
	if rows[2][3] != "VNQ" {
		t.Errorf("expected VNQ second, got %v", rows[2][3])
	}
}

func TestConsolidatePositionsWeightedAvgAndConflicts(t *testing.T) {
	t.Run("weighted average price", func(t *testing.T) {
		got := consolidatePositions([]extractedPosition{
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "100,00", Quantidade: "2", PrecoMedio: "50,00"},
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "200,00", Quantidade: "2", PrecoMedio: "100,00"},
		})
		if len(got) != 1 {
			t.Fatalf("expected 1 position, got %d", len(got))
		}
		if got[0].ValorMercado != "300,00" || got[0].Quantidade != "4" || got[0].PrecoMedio != "75,00" {
			t.Fatalf("unexpected consolidated values: %+v", got[0])
		}
	})

	t.Run("keeps conflicting currency separate", func(t *testing.T) {
		got := consolidatePositions([]extractedPosition{
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "100,00"},
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "BRL", ValorMercado: "200,00"},
		})
		if len(got) != 2 {
			t.Fatalf("expected 2 positions when currency differs, got %d", len(got))
		}
	})

	t.Run("keeps conflicting class separate", func(t *testing.T) {
		got := consolidatePositions([]extractedPosition{
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "100,00"},
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "REITs", Moeda: "USD", ValorMercado: "200,00"},
		})
		if len(got) != 2 {
			t.Fatalf("expected 2 positions when class differs, got %d", len(got))
		}
	})

	t.Run("keeps invalid decimal separate", func(t *testing.T) {
		got := consolidatePositions([]extractedPosition{
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "100,00"},
			{DataBase: "2026-02-28", Instituicao: "Avenue", Conta: "1", AtivoID: "ABC", Classe: "stocks", Moeda: "USD", ValorMercado: "invalido"},
		})
		if len(got) != 2 {
			t.Fatalf("expected 2 positions when decimal is invalid, got %d", len(got))
		}
	})
}
