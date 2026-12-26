package letters

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestExtractSuccessAndEndpointResolution(t *testing.T) {
	pdfBytes := []byte("%PDF-1.4 conteudo da carta mensal")
	expectedFileData := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdfBytes)

	tests := []struct {
		name     string
		basePath string
		wantPath string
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
					t.Errorf("expected Authorization 'Bearer test-api-key', got %q", got)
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
					t.Errorf("expected temperature 0, got %v", req["temperature"])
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
				userMsg := msgs[1].(map[string]any)
				if userMsg["role"] != "user" {
					t.Errorf("expected second message role=user, got %v", userMsg["role"])
				}
				contentArr, ok := userMsg["content"].([]any)
				if !ok || len(contentArr) != 2 {
					t.Fatalf("expected 2 user content parts, got %v", userMsg["content"])
				}
				filePart := contentArr[0].(map[string]any)
				fileObj := filePart["file"].(map[string]any)
				if fileObj["filename"] != "carta-2026-12.pdf" {
					t.Errorf("expected filename carta-2026-12.pdf, got %v", fileObj["filename"])
				}
				if fileObj["file_data"] != expectedFileData {
					t.Errorf("unexpected file_data")
				}

				innerJSON, _ := json.Marshal(map[string]string{
					"title":              "<b>Carta de Dezembro 2026</b><script>alert(1)</script>",
					"executive_summary":  `<p class="lead" onclick="x()">Resumo <b>executivo</b>.</p><script>evil()</script>`,
					"global_scenario":    `<p style="color:red">Juros nos <i>EUA</i>.</p><ul><li>Fed</li></ul>`,
					"national_scenario":  `<blockquote>Selic em patamar restritivo.</blockquote><img src="x" onerror="alert(1)">`,
					"portfolio_strategy": `<p>Manter <strong>caixa</strong> e renda fixa.</p>`,
				})
				respPayload, _ := json.Marshal(map[string]any{
					"choices": []map[string]any{
						{"message": map[string]string{"content": string(innerJSON)}},
					},
				})
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(respPayload)
			}))
			defer server.Close()

			ext := &AIExtractor{
				HTTP:    server.Client(),
				BaseURL: server.URL + tc.basePath,
				APIKey:  "test-api-key",
				Model:   "test-model",
			}
			got, err := ext.Extract(context.Background(), "carta-2026-12.pdf", pdfBytes)
			if err != nil {
				t.Fatalf("Extract returned error: %v", err)
			}

			if got.Title != "Carta de Dezembro 2026" {
				t.Errorf("Title = %q, want %q", got.Title, "Carta de Dezembro 2026")
			}
			if got.ExecutiveSummary != "<p>Resumo <strong>executivo</strong>.</p>" {
				t.Errorf("ExecutiveSummary = %q", got.ExecutiveSummary)
			}
			if got.GlobalScenario != "<p>Juros nos <em>EUA</em>.</p><ul><li>Fed</li></ul>" {
				t.Errorf("GlobalScenario = %q", got.GlobalScenario)
			}
			if got.NationalScenario != "<blockquote>Selic em patamar restritivo.</blockquote>" {
				t.Errorf("NationalScenario = %q", got.NationalScenario)
			}
			if got.PortfolioStrategy != "<p>Manter <strong>caixa</strong> e renda fixa.</p>" {
				t.Errorf("PortfolioStrategy = %q", got.PortfolioStrategy)
			}
		})
	}
}

func TestExtractMissingConfigSkipsNetwork(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	cases := []struct {
		name string
		ext  *AIExtractor
	}{
		{name: "missing api key", ext: &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, Model: "m"}},
		{name: "missing model", ext: &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k"}},
		{name: "missing base url", ext: &AIExtractor{HTTP: server.Client(), APIKey: "k", Model: "m"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called = false
			_, err := tc.ext.Extract(context.Background(), "carta.pdf", []byte("%PDF-1.4 ok"))
			if !errors.Is(err, ErrMissingConfig) {
				t.Fatalf("expected ErrMissingConfig, got %v", err)
			}
			if called {
				t.Fatal("expected network not to be called when config is missing")
			}
		})
	}
}

func TestExtractInvalidPDFSkipsNetwork(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}

	t.Run("non-pdf extension", func(t *testing.T) {
		called = false
		_, err := ext.Extract(context.Background(), "carta.txt", []byte("%PDF-1.4 ok"))
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
		if called {
			t.Fatal("expected no network call")
		}
	})

	t.Run("missing pdf magic bytes", func(t *testing.T) {
		called = false
		_, err := ext.Extract(context.Background(), "carta.pdf", []byte("not a pdf"))
		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected ErrInvalidInput, got %v", err)
		}
		if called {
			t.Fatal("expected no network call")
		}
	})

	t.Run("pdf exceeds 15 MiB", func(t *testing.T) {
		called = false
		big := append([]byte("%PDF-1.4"), bytes.Repeat([]byte("a"), MaxPDFSizeBytes)...)
		_, err := ext.Extract(context.Background(), "carta.pdf", big)
		if !errors.Is(err, ErrPDFTooLarge) {
			t.Fatalf("expected ErrPDFTooLarge, got %v", err)
		}
		if called {
			t.Fatal("expected no network call")
		}
	})
}

func TestExtractUnreadablePDF(t *testing.T) {
	t.Run("all fields empty", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"\",\"executive_summary\":\"\",\"global_scenario\":\"\",\"national_scenario\":\"\",\"portfolio_strategy\":\"\"}"}}]}`))
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "vazio.pdf", []byte("%PDF-1.4 empty"))
		if !errors.Is(err, ErrUnreadablePDF) {
			t.Fatalf("expected ErrUnreadablePDF, got %v", err)
		}
	})

	t.Run("only stripped html/scripts", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"   \",\"executive_summary\":\"<script>x</script>\",\"global_scenario\":\"<p>   </p>\",\"national_scenario\":\"\",\"portfolio_strategy\":\"\"}"}}]}`))
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "vazio.pdf", []byte("%PDF-1.4 empty"))
		if !errors.Is(err, ErrUnreadablePDF) {
			t.Fatalf("expected ErrUnreadablePDF, got %v", err)
		}
	})
}

func TestExtractUpstreamErrors(t *testing.T) {
	t.Run("non-2xx status", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "upstream failure", http.StatusBadGateway)
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("invalid outer JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`not-json`))
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("empty choices", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[]}`))
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("invalid inner content JSON", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not-json"}}]}`))
		}))
		defer server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream, got %v", err)
		}
	})

	t.Run("network error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		server.Close()

		ext := &AIExtractor{HTTP: server.Client(), BaseURL: server.URL, APIKey: "k", Model: "m"}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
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

		ext := &AIExtractor{
			HTTP:    &http.Client{Timeout: 20 * time.Millisecond},
			BaseURL: server.URL,
			APIKey:  "k",
			Model:   "m",
		}
		_, err := ext.Extract(context.Background(), "a.pdf", []byte("%PDF-1.4"))
		if !errors.Is(err, ErrUpstream) {
			t.Fatalf("expected ErrUpstream on timeout, got %v", err)
		}
	})
}

func TestNewAIExtractorFromEnv(t *testing.T) {
	t.Setenv("EXPERIENTIALLABS_API_KEY", "env-key")
	t.Setenv("EXPERIENTIALLABS_MODEL", "env-model")
	t.Setenv("EXPERIENTIALLABS_BASE_URL", "https://api.experientiallabs.ai")

	ext := NewAIExtractorFromEnv()
	if ext.APIKey != "env-key" || ext.Model != "env-model" || ext.BaseURL != "https://api.experientiallabs.ai" {
		t.Fatalf("unexpected extractor from env: %+v", ext)
	}
	if ext.HTTP == nil || ext.HTTP.Timeout == 0 {
		t.Fatalf("expected non-nil HTTP client with timeout, got %+v", ext.HTTP)
	}
}
