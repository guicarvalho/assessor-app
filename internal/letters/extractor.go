package letters

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

var (
	// ErrMissingConfig indica que as variáveis EXPERIENTIALLABS_* não estão configuradas.
	ErrMissingConfig = errors.New("serviço de extração com IA não configurado")
	// ErrUpstream indica falha de rede, timeout, status HTTP não-2xx ou JSON inválido no provedor de IA.
	ErrUpstream = errors.New("falha na comunicação com o serviço de IA")
	// ErrUnreadablePDF indica que o PDF está ilegível ou não possui conteúdo extraível para a carta.
	ErrUnreadablePDF = errors.New("PDF ilegível ou sem conteúdo extraível para a carta")
)

const (
	defaultExtractorTimeout   = 60 * time.Second
	maxExtractorResponseBytes = 10 << 20
)

const letterExtractorSystemPrompt = `Você é um assistente editorial especializado em cartas mensais de gestão de carteiras de investimentos em português do Brasil (PT-BR).
Analise o PDF anexado e extraia o conteúdo estruturado da carta mensal respondendo exclusivamente com um objeto JSON no formato:
{"title":"","executive_summary":"","global_scenario":"","national_scenario":"","portfolio_strategy":""}
Regras:
- "title": texto plano conciso para o título da carta (sem tags HTML).
- "executive_summary", "global_scenario", "national_scenario" e "portfolio_strategy": HTML semântico simples usando apenas as tags <p>, <br>, <strong>, <em>, <ul>, <ol>, <li> e <blockquote>, sem atributos.
- Preserve fidelidade ao documento original sem inventar números ou fatos.
- Se alguma seção não constar no documento, retorne string vazia para ela.
- Se o PDF estiver ilegível ou não contiver conteúdo aproveitável, retorne todos os campos vazios.`

// Extractor abstrai a extração de conteúdo estruturado de uma carta a partir de um PDF.
type Extractor interface {
	Extract(ctx context.Context, filename string, pdfData []byte) (ExtractedLetter, error)
}

// AIExtractor chama um endpoint OpenAI-compatible (EXPERIENTIALLABS_*) para extrair campos da carta mensal.
type AIExtractor struct {
	HTTP    *http.Client
	BaseURL string
	APIKey  string
	Model   string
}

// NewAIExtractorFromEnv cria um AIExtractor a partir das variáveis de ambiente EXPERIENTIALLABS_*.
func NewAIExtractorFromEnv() *AIExtractor {
	return &AIExtractor{
		HTTP:    &http.Client{Timeout: defaultExtractorTimeout},
		BaseURL: os.Getenv("EXPERIENTIALLABS_BASE_URL"),
		APIKey:  os.Getenv("EXPERIENTIALLABS_API_KEY"),
		Model:   os.Getenv("EXPERIENTIALLABS_MODEL"),
	}
}

type extractorChatRequest struct {
	Model          string                  `json:"model"`
	Temperature    float64                 `json:"temperature"`
	ResponseFormat extractorResponseFormat `json:"response_format"`
	Messages       []extractorChatMessage  `json:"messages"`
}

type extractorResponseFormat struct {
	Type string `json:"type"`
}

type extractorChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type extractorFilePart struct {
	Type string            `json:"type"`
	File extractorFileData `json:"file"`
}

type extractorFileData struct {
	Filename string `json:"filename"`
	FileData string `json:"file_data"`
}

type extractorTextPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type extractorChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Extract valida o PDF, envia ao provedor de IA e devolve os campos sanitizados da carta.
func (e *AIExtractor) Extract(ctx context.Context, filename string, pdfData []byte) (ExtractedLetter, error) {
	cleanName, err := ValidatePDF(filename, pdfData)
	if err != nil {
		return ExtractedLetter{}, err
	}
	if strings.TrimSpace(e.APIKey) == "" || strings.TrimSpace(e.Model) == "" || strings.TrimSpace(e.BaseURL) == "" {
		return ExtractedLetter{}, ErrMissingConfig
	}

	httpClient := e.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultExtractorTimeout}
	}

	endpoint := resolveCompletionsEndpoint(e.BaseURL)
	payload := extractorChatRequest{
		Model:          e.Model,
		Temperature:    0,
		ResponseFormat: extractorResponseFormat{Type: "json_object"},
		Messages: []extractorChatMessage{
			{Role: "system", Content: letterExtractorSystemPrompt},
			{
				Role: "user",
				Content: []any{
					extractorFilePart{
						Type: "file",
						File: extractorFileData{
							Filename: cleanName,
							FileData: "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdfData),
						},
					},
					extractorTextPart{
						Type: "text",
						Text: "Extraia título, resumo executivo, cenário global, cenário nacional e impacto/estratégia da carteira deste PDF para o JSON especificado.",
					},
				},
			},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return ExtractedLetter{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ExtractedLetter{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	req.Header.Set("Authorization", "Bearer "+e.APIKey)
	req.Header.Set("Content-Type", "application/json")

	log.Printf("letters-extract: POST %s model=%s filename=%q bytes=%d", endpoint, e.Model, cleanName, len(pdfData))
	resp, err := httpClient.Do(req)
	if err != nil {
		log.Printf("letters-extract: request error endpoint=%s err=%v", endpoint, err)
		return ExtractedLetter{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxExtractorResponseBytes))
	if err != nil {
		log.Printf("letters-extract: read body error endpoint=%s err=%v", endpoint, err)
		return ExtractedLetter{}, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("letters-extract: upstream status=%d endpoint=%s body=%s", resp.StatusCode, endpoint, truncateForLog(respBytes, 512))
		return ExtractedLetter{}, fmt.Errorf("%w: status HTTP %d", ErrUpstream, resp.StatusCode)
	}

	var chatResp extractorChatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil {
		log.Printf("letters-extract: invalid chat json endpoint=%s err=%v body=%s", endpoint, err, truncateForLog(respBytes, 512))
		return ExtractedLetter{}, fmt.Errorf("%w: resposta JSON inválida: %v", ErrUpstream, err)
	}
	if len(chatResp.Choices) == 0 {
		log.Printf("letters-extract: empty choices endpoint=%s", endpoint)
		return ExtractedLetter{}, fmt.Errorf("%w: resposta sem choices", ErrUpstream)
	}

	var raw ExtractedLetter
	if err := json.Unmarshal([]byte(chatResp.Choices[0].Message.Content), &raw); err != nil {
		log.Printf("letters-extract: invalid content json endpoint=%s err=%v content=%s", endpoint, err, truncateForLog([]byte(chatResp.Choices[0].Message.Content), 512))
		return ExtractedLetter{}, fmt.Errorf("%w: conteúdo JSON inválido: %v", ErrUpstream, err)
	}

	out := ExtractedLetter{
		Title:             PlainText(raw.Title),
		ExecutiveSummary:  SanitizeHTML(raw.ExecutiveSummary),
		GlobalScenario:    SanitizeHTML(raw.GlobalScenario),
		NationalScenario:  SanitizeHTML(raw.NationalScenario),
		PortfolioStrategy: SanitizeHTML(raw.PortfolioStrategy),
	}

	if out.Title == "" && out.ExecutiveSummary == "" && out.GlobalScenario == "" && out.NationalScenario == "" && out.PortfolioStrategy == "" {
		log.Printf("letters-extract: empty content endpoint=%s filename=%q", endpoint, cleanName)
		return ExtractedLetter{}, ErrUnreadablePDF
	}

	return out, nil
}

func resolveCompletionsEndpoint(baseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(base, "/v1") {
		return base + "/chat/completions"
	}
	return base + "/v1/chat/completions"
}

func truncateForLog(b []byte, limit int) string {
	s := strings.TrimSpace(string(b))
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "..."
}
