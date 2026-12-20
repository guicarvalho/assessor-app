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
	"math/big"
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
Se o mesmo ativo aparecer em múltiplas linhas na mesma conta (por exemplo, separado por tipo de conta C/O ou frações), consolide somando valor_mercado e quantidade e calculando o preco_medio ponderado.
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
	consolidated := consolidatePositions(extracted.Positions)
	log.Printf("pdfimport: extracted positions=%d consolidated=%d endpoint=%s filename=%q", len(extracted.Positions), len(consolidated), endpoint, filename)

	rows := make([][]string, 0, len(consolidated)+1)
	rows = append(rows, []string{
		"data_base", "instituicao", "conta", "ativo_id", "ativo",
		"classe", "moeda", "valor_mercado", "emissor", "pais",
		"quantidade", "preco_medio",
	})
	for _, p := range consolidated {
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

func consolidatePositions(positions []extractedPosition) []extractedPosition {
	result := make([]extractedPosition, 0, len(positions))
	indexByKey := make(map[string]int, len(positions))

	for _, p := range positions {
		key := strings.Join([]string{
			strings.TrimSpace(p.DataBase),
			strings.TrimSpace(p.Instituicao),
			strings.TrimSpace(p.Conta),
			strings.TrimSpace(p.AtivoID),
		}, "\x00")
		if strings.TrimSpace(p.AtivoID) == "" {
			result = append(result, p)
			continue
		}
		idx, exists := indexByKey[key]
		if !exists {
			indexByKey[key] = len(result)
			result = append(result, p)
			continue
		}

		merged, ok := mergePositions(result[idx], p)
		if !ok {
			result = append(result, p)
			continue
		}
		result[idx] = merged
	}
	return result
}

func mergePositions(a, b extractedPosition) (extractedPosition, bool) {
	if !strings.EqualFold(strings.TrimSpace(a.Moeda), strings.TrimSpace(b.Moeda)) {
		return extractedPosition{}, false
	}
	if !strings.EqualFold(strings.TrimSpace(a.Classe), strings.TrimSpace(b.Classe)) {
		return extractedPosition{}, false
	}
	valA, okA := parseDecimal(a.ValorMercado)
	valB, okB := parseDecimal(b.ValorMercado)
	if !okA || !okB {
		return extractedPosition{}, false
	}

	out := a
	out.ValorMercado = formatDecimal(new(big.Rat).Add(valA, valB), 2, 2)

	qtyA, hasQtyA := parseDecimal(a.Quantidade)
	qtyB, hasQtyB := parseDecimal(b.Quantidade)
	avgA, hasAvgA := parseDecimal(a.PrecoMedio)
	avgB, hasAvgB := parseDecimal(b.PrecoMedio)

	if strings.TrimSpace(a.Quantidade) != "" && !hasQtyA {
		return extractedPosition{}, false
	}
	if strings.TrimSpace(b.Quantidade) != "" && !hasQtyB {
		return extractedPosition{}, false
	}

	switch {
	case hasQtyA && hasQtyB:
		totalQty := new(big.Rat).Add(qtyA, qtyB)
		out.Quantidade = formatDecimal(totalQty, 0, 8)
		if hasAvgA && hasAvgB && totalQty.Sign() > 0 {
			costA := new(big.Rat).Mul(qtyA, avgA)
			costB := new(big.Rat).Mul(qtyB, avgB)
			weighted := new(big.Rat).Quo(new(big.Rat).Add(costA, costB), totalQty)
			out.PrecoMedio = formatDecimal(weighted, 2, 6)
		} else if strings.TrimSpace(out.PrecoMedio) == "" {
			out.PrecoMedio = b.PrecoMedio
		}
	case hasQtyB:
		out.Quantidade = b.Quantidade
		if strings.TrimSpace(out.PrecoMedio) == "" {
			out.PrecoMedio = b.PrecoMedio
		}
	}

	if strings.TrimSpace(out.Ativo) == "" {
		out.Ativo = b.Ativo
	}
	if strings.TrimSpace(out.Emissor) == "" {
		out.Emissor = b.Emissor
	}
	if strings.TrimSpace(out.Pais) == "" {
		out.Pais = b.Pais
	}
	return out, true
}

func parseDecimal(raw string) (*big.Rat, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "-") {
		return nil, false
	}
	if strings.Count(s, ",") > 1 || strings.Contains(s, ".") {
		return nil, false
	}
	normalized := strings.Replace(s, ",", ".", 1)
	r, ok := new(big.Rat).SetString(normalized)
	if !ok || r.Sign() < 0 {
		return nil, false
	}
	return r, true
}

func formatDecimal(r *big.Rat, minScale, maxScale int) string {
	s := r.FloatString(maxScale)
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if !hasDot {
		return intPart
	}
	for len(fracPart) > minScale && strings.HasSuffix(fracPart, "0") {
		fracPart = fracPart[:len(fracPart)-1]
	}
	if fracPart == "" {
		return intPart
	}
	return intPart + "," + fracPart
}
