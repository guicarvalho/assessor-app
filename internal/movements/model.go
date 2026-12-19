package movements

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

// EventType classifica os tipos de movimentação suportados no histórico.
type EventType string

const (
	EventBuy    EventType = "buy"
	EventSell   EventType = "sell"
	EventIncome EventType = "income"
)

const (
	DirectionCredit = "Credito"
	DirectionDebit  = "Debito"
)

const (
	MovementTransferSettlement = "Transferência - Liquidação"
	MovementDividend           = "Dividendo"
	MovementJCP                = "Juros Sobre Capital Próprio"
	MovementYield              = "Rendimento"
)

const naturalKeySep = "\x1f"

// Movement representa uma movimentação suportada da B3 já normalizada.
type Movement struct {
	ID             string    `json:"id,omitempty"`
	MovementDate   string    `json:"movement_date"`
	Direction      string    `json:"direction"`
	MovementType   string    `json:"movement_type"`
	EventType      EventType `json:"event_type"`
	Ticker         string    `json:"ticker"`
	Product        string    `json:"product"`
	Institution    string    `json:"institution"`
	Quantity       string    `json:"quantity"`
	UnitPrice      *string   `json:"unit_price"`
	OperationValue string    `json:"operation_value"`
	NaturalKeyHash string    `json:"-"`
}

// RawRow contém os campos brutos lidos de uma linha da planilha da B3.
type RawRow struct {
	Date           string
	Direction      string
	MovementType   string
	Product        string
	Institution    string
	Quantity       string
	UnitPrice      string
	OperationValue string
}

// TypeTotal resume quantidade e valor total (BRL) por tipo de evento.
type TypeTotal struct {
	Count    int    `json:"count"`
	TotalBRL string `json:"total_brl"`
}

// ImportSummary apresenta os contadores da prévia de importação.
type ImportSummary struct {
	NewCount         int                     `json:"new_count"`
	DuplicateCount   int                     `json:"duplicate_count"`
	UnsupportedCount int                     `json:"unsupported_count"`
	TotalsByType     map[EventType]TypeTotal `json:"totals_by_type"`
}

// ParseResult reúne as movimentações suportadas (sem duplicatas intra-arquivo) e o resumo.
type ParseResult struct {
	Movements []Movement
	Summary   ImportSummary
}

// ExtractTicker obtém o código antes de " - " preservando a descrição completa no campo Product.
func ExtractTicker(product string) string {
	trimmed := strings.TrimSpace(product)
	if trimmed == "" {
		return ""
	}
	if left, _, ok := strings.Cut(trimmed, " - "); ok {
		left = strings.TrimSpace(left)
		if left != "" {
			return left
		}
	}
	return trimmed
}

// NormalizeDirection padroniza "Credito"/"Crédito" e "Debito"/"Débito".
func NormalizeDirection(raw string) (string, error) {
	switch strings.TrimSpace(raw) {
	case DirectionCredit, "Crédito":
		return DirectionCredit, nil
	case DirectionDebit, "Débito":
		return DirectionDebit, nil
	default:
		return "", fmt.Errorf("direção inválida: %q", raw)
	}
}

// ClassifyEvent mapeia o tipo de movimentação e direção da B3 para EventType.
// Retorna ok=false e err=nil para eventos não suportados (ignorados sem erro).
func ClassifyEvent(movementType, direction string) (EventType, bool, error) {
	mt := strings.TrimSpace(movementType)
	switch mt {
	case MovementTransferSettlement:
		dir, err := NormalizeDirection(direction)
		if err != nil {
			return "", false, fmt.Errorf("movimentação %q com %w", mt, err)
		}
		if dir == DirectionCredit {
			return EventBuy, true, nil
		}
		return EventSell, true, nil
	case MovementDividend, MovementJCP, MovementYield:
		return EventIncome, true, nil
	default:
		return "", false, nil
	}
}

// ParseDate converte DD/MM/YYYY, YYYY-MM-DD ou número serial do Excel para YYYY-MM-DD.
func ParseDate(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("data vazia")
	}

	if t, err := time.Parse("02/01/2006", s); err == nil {
		return t.Format("2006-01-02"), nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Format("2006-01-02"), nil
	}
	if serial, err := strconv.ParseFloat(s, 64); err == nil && serial > 0 {
		t, err := excelize.ExcelDateToTime(serial, false)
		if err != nil {
			return "", fmt.Errorf("data serial inválida %q: %w", raw, err)
		}
		return t.Format("2006-01-02"), nil
	}
	return "", fmt.Errorf("data inválida: %q", raw)
}

// ParseDecimal interpreta decimais no formato BR ou US e retorna representação canônica sem zeros supérfluos.
func ParseDecimal(raw string) (string, error) {
	r, err := parseRat(raw)
	if err != nil {
		return "", err
	}
	return formatCanonicalRat(r), nil
}

// ParseOptionalDecimal trata vazio e travessões ("-", "—", "–") como nil.
func ParseOptionalDecimal(raw string) (*string, error) {
	s := strings.TrimSpace(raw)
	switch s {
	case "", "-", "—", "–":
		return nil, nil
	}
	v, err := ParseDecimal(s)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ParseMoney converte valor monetário preservando precisão de 2 casas decimais.
func ParseMoney(raw string) (string, error) {
	r, err := parseRat(raw)
	if err != nil {
		return "", err
	}
	return r.FloatString(2), nil
}

func parseRat(raw string) (*big.Rat, error) {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, "\u00a0", "")
	s = strings.TrimPrefix(s, "R$")
	s = strings.TrimPrefix(s, "r$")
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "—" || s == "–" {
		return nil, fmt.Errorf("número inválido: %q", raw)
	}

	lastComma := strings.LastIndex(s, ",")
	lastDot := strings.LastIndex(s, ".")
	switch {
	case lastComma >= 0 && lastDot >= 0:
		if lastComma > lastDot {
			// Formato BR: 1.234,56
			s = strings.ReplaceAll(s, ".", "")
			s = strings.ReplaceAll(s, ",", ".")
		} else {
			// Formato US: 1,234.56
			s = strings.ReplaceAll(s, ",", "")
		}
	case lastComma >= 0:
		// Formato BR sem milhar: 12,34
		s = strings.ReplaceAll(s, ",", ".")
	}

	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("número inválido: %q", raw)
	}
	return r, nil
}

// formatCanonicalRat formata big.Rat em string decimal sem zeros à direita após o ponto.
func formatCanonicalRat(r *big.Rat) string {
	// 10 casas cobrem quantidades fracionárias e preços unitários da B3 sem ruído de ponto flutuante.
	s := r.FloatString(10)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// ComputeNaturalKeyHash calcula o SHA-256 hex canônico dos 8 campos da chave natural.
func ComputeNaturalKeyHash(m Movement) string {
	date := strings.TrimSpace(m.MovementDate)
	if normDate, err := ParseDate(date); err == nil {
		date = normDate
	}

	dir := strings.TrimSpace(m.Direction)
	if normDir, err := NormalizeDirection(dir); err == nil {
		dir = normDir
	}

	qty := strings.TrimSpace(m.Quantity)
	if normQty, err := ParseDecimal(qty); err == nil {
		qty = normQty
	}

	unitPrice := ""
	if m.UnitPrice != nil {
		unitPrice = strings.TrimSpace(*m.UnitPrice)
		if normPrice, err := ParseDecimal(unitPrice); err == nil {
			unitPrice = normPrice
		}
	}

	opVal := strings.TrimSpace(m.OperationValue)
	if normVal, err := ParseMoney(opVal); err == nil {
		opVal = normVal
	}

	canonical := strings.Join([]string{
		date,
		dir,
		strings.TrimSpace(m.MovementType),
		strings.TrimSpace(m.Product),
		strings.TrimSpace(m.Institution),
		qty,
		unitPrice,
		opVal,
	}, naturalKeySep)

	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

// BuildMovement valida, classifica e normaliza uma linha bruta da planilha da B3.
// Retorna ok=false e err=nil para eventos não suportados.
func BuildMovement(row RawRow) (Movement, bool, error) {
	eventType, ok, err := ClassifyEvent(row.MovementType, row.Direction)
	if err != nil {
		return Movement{}, false, err
	}
	if !ok {
		return Movement{}, false, nil
	}

	dir, err := NormalizeDirection(row.Direction)
	if err != nil {
		return Movement{}, false, err
	}

	date, err := ParseDate(row.Date)
	if err != nil {
		return Movement{}, false, err
	}

	product := strings.TrimSpace(row.Product)
	if product == "" {
		return Movement{}, false, fmt.Errorf("produto vazio")
	}
	ticker := ExtractTicker(product)
	if ticker == "" {
		return Movement{}, false, fmt.Errorf("ticker vazio")
	}

	institution := strings.TrimSpace(row.Institution)
	if institution == "" {
		return Movement{}, false, fmt.Errorf("instituição vazia")
	}

	quantity, err := ParseDecimal(row.Quantity)
	if err != nil {
		return Movement{}, false, fmt.Errorf("quantidade inválida: %w", err)
	}

	unitPrice, err := ParseOptionalDecimal(row.UnitPrice)
	if err != nil {
		return Movement{}, false, fmt.Errorf("preço unitário inválido: %w", err)
	}

	operationValue, err := ParseMoney(row.OperationValue)
	if err != nil {
		return Movement{}, false, fmt.Errorf("valor da operação inválido: %w", err)
	}

	m := Movement{
		MovementDate:   date,
		Direction:      dir,
		MovementType:   strings.TrimSpace(row.MovementType),
		EventType:      eventType,
		Ticker:         ticker,
		Product:        product,
		Institution:    institution,
		Quantity:       quantity,
		UnitPrice:      unitPrice,
		OperationValue: operationValue,
	}
	m.NaturalKeyHash = ComputeNaturalKeyHash(m)
	return m, true, nil
}
