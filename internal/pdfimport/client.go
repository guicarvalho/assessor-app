package pdfimport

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
	// ErrMissingConfig indicates required experientiallabs.ai environment/client settings are absent.
	ErrMissingConfig = errors.New("configuração da experientiallabs.ai ausente")
	// ErrUpstream indicates a network, HTTP status, timeout, or invalid JSON failure from experientiallabs.ai.
	ErrUpstream = errors.New("falha na comunicação com experientiallabs.ai")
	// ErrUnreadablePDF indicates the PDF could not be read or yielded no identifiable portfolio positions.
	ErrUnreadablePDF = errors.New("PDF ilegível ou sem posições identificáveis")
)

const (
	defaultTimeout   = 60 * time.Second
	maxResponseBytes = 10 << 20
)

const systemPrompt = `Você é um extrator de posições de carteiras de investimentos em PDF.
Extraia todas as posições identificáveis e responda exclusivamente com um objeto JSON no formato:
{"positions":[{"data_base":"YYYY-MM-DD","instituicao":"","conta":"","ativo_id":"","ativo":"","classe":"","moeda":"BRL","valor_mercado":"0,00","emissor":"","pais":"","quantidade":"","preco_medio":""}]}
Use strings para todos os campos, separador decimal com vírgula (ex: "1500,50") e data_base no formato YYYY-MM-DD.
As classes válidas são: ações, FIIs, ETFs, ETFs internacionais, CDBs, títulos públicos, fundos, stocks, REITs, bonds, outros.
Se o PDF estiver ilegível ou não contiver posições identificáveis, retorne {"positions":[]}.`

// Client calls an OpenAI-compatible chat completions endpoint to extract portfolio rows from a PDF.
type Client struct {
	HTTP    *http.Client
	BaseURL string
	APIKey  string
	Model   string
}

// NewClientFromEnv builds a Client from EXPERIENTIALLABS_* environment variables.
func NewClientFromEnv() Client {
	return Client{
		HTTP:    &http.Client{Timeout: defaultTimeout},
		BaseURL: os.Getenv("EXPERIENTIALLABS_BASE_URL"),
		APIKey:  os.Getenv("EXPERIENTIALLABS_API_KEY"),
		Model:   os.Getenv("EXPERIENTIALLABS_MODEL"),
	}
}

type chatRequest struct {
	Model          string         `json:"model"`
	Temperature    float64        `json:"temperature"`
	ResponseFormat responseFormat `json:"response_format"`
	Messages       []chatMessage  `json:"messages"`
}

type responseFormat struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type filePart struct {
	Type string   `json:"type"`
	File fileData `json:"file"`
}

type fileData struct {
	Filename string `json:"filename"`
	FileData string `json:"file_data"`
}

type textPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type extractedPayload struct {
	Positions []extractedPosition `json:"positions"`
}

type extractedPosition struct {
	DataBase     string `json:"data_base"`
	Instituicao  string `json:"instituicao"`
	Conta        string `json:"conta"`
	AtivoID      string `json:"ativo_id"`
	Ativo        string `json:"ativo"`
	Classe       string `json:"classe"`
	Moeda        string `json:"moeda"`
	ValorMercado string `json:"valor_mercado"`
	Emissor      string `json:"emissor"`
	Pais         string `json:"pais"`
	Quantidade   string `json:"quantidade"`
	PrecoMedio   string `json:"preco_medio"`
}

// Extract sends pdfData to experientiallabs.ai and returns canonical 12-column CSV rows.
func (c Client) Extract(ctx context.Context, filename string, pdfData []byte) ([][]string, error) {
	if strings.TrimSpace(c.APIKey) == "" || strings.TrimSpace(c.Model) == "" || strings.TrimSpace(c.BaseURL) == "" {
		return nil, ErrMissingConfig
	}
	if len(pdfData) == 0 {
		return nil, ErrUnreadablePDF
	}
	if strings.TrimSpace(filename) == "" {
		filename = "carteira.pdf"
	}

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}

	endpoint := resolveCompletionsEndpoint(c.BaseURL)
	payload := chatRequest{
		Model:          c.Model,
		Temperature:    0,
		ResponseFormat: responseFormat{Type: "json_object"},
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt},
			{
				Role: "user",
				Content: []any{
					filePart{
						Type: "file",
						File: fileData{
							Filename: filename,
							FileData: "data:application/pdf;base64," + base64.StdEncoding.EncodeToString(pdfData),
						},
					},
					textPart{
						Type: "text",
						Text: "Extraia as posições da carteira deste PDF para o JSON especificado.",
					},
				},
			},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	req.Header.Set("Content-Type", "application/json")

	log.Printf("pdfimport: POST %s model=%s filename=%q bytes=%d", endpoint, c.Model, filename, len(pdfData))
	resp, err := httpClient.Do(req)
	if err != nil {
		log.Printf("pdfimport: request error endpoint=%s err=%v", endpoint, err)
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		log.Printf("pdfimport: read body error endpoint=%s err=%v", endpoint, err)
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Printf("pdfimport: upstream status=%d endpoint=%s body=%s", resp.StatusCode, endpoint, truncateForLog(respBytes, 512))
		return nil, fmt.Errorf("%w: status HTTP %d", ErrUpstream, resp.StatusCode)
	}

	var chatResp chatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil {
		log.Printf("pdfimport: invalid chat json endpoint=%s err=%v body=%s", endpoint, err, truncateForLog(respBytes, 512))
		return nil, fmt.Errorf("%w: resposta JSON inválida: %v", ErrUpstream, err)
	}
	if len(chatResp.Choices) == 0 {
		log.Printf("pdfimport: empty choices endpoint=%s", endpoint)
		return nil, fmt.Errorf("%w: resposta sem choices", ErrUpstream)
	}

	var extracted extractedPayload
	if err := json.Unmarshal([]byte(chatResp.Choices[0].Message.Content), &extracted); err != nil {
		log.Printf("pdfimport: invalid content json endpoint=%s err=%v content=%s", endpoint, err, truncateForLog([]byte(chatResp.Choices[0].Message.Content), 512))
		return nil, fmt.Errorf("%w: conteúdo JSON inválido: %v", ErrUpstream, err)
	}
	if len(extracted.Positions) == 0 {
		log.Printf("pdfimport: empty positions endpoint=%s filename=%q", endpoint, filename)
		return nil, ErrUnreadablePDF
	}
	log.Printf("pdfimport: extracted positions=%d endpoint=%s filename=%q", len(extracted.Positions), endpoint, filename)

	rows := make([][]string, 0, len(extracted.Positions)+1)
	rows = append(rows, []string{
		"data_base", "instituicao", "conta", "ativo_id", "ativo",
		"classe", "moeda", "valor_mercado", "emissor", "pais",
		"quantidade", "preco_medio",
	})
	for _, p := range extracted.Positions {
		rows = append(rows, []string{
			p.DataBase,
			p.Instituicao,
			p.Conta,
			p.AtivoID,
			p.Ativo,
			p.Classe,
			p.Moeda,
			p.ValorMercado,
			p.Emissor,
			p.Pais,
			p.Quantidade,
			p.PrecoMedio,
		})
	}
	return rows, nil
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
