package recommendations

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
)

const (
	StatusPending   = "pending"
	StatusExecuted  = "executed"
	StatusDiscarded = "discarded"

	OperationBuy  = "buy"
	OperationSell = "sell"

	TargetTotal  = "total"
	TargetAmount = "amount"
)

var (
	ErrInvalidInput = errors.New("dados inválidos")
	ErrNotFound     = errors.New("recomendação não encontrada")

	// AssetClasses mantém a lista canônica de 11 classes adotada em internal/csvimport e web/app.js.
	AssetClasses = []string{
		"ações",
		"FIIs",
		"ETFs",
		"ETFs internacionais",
		"CDBs",
		"títulos públicos",
		"fundos",
		"stocks",
		"REITs",
		"bonds",
		"outros",
	}

	assetClassMap = func() map[string]string {
		m := make(map[string]string, len(AssetClasses))
		for _, c := range AssetClasses {
			m[strings.ToLower(c)] = c
		}
		return m
	}()

	canonicalDecimalRe = regexp.MustCompile(`^\d+(\.\d{1,2})?$`)
	maxAmountBRL, _    = new(big.Rat).SetString("9999999999999999.99")
)

// Item representa um item persistido de uma recomendação.
type Item struct {
	ID         string  `json:"id"`
	Operation  string  `json:"operation"`
	AssetClass string  `json:"asset_class"`
	Asset      string  `json:"asset"`
	TargetType string  `json:"target_type"`
	AmountBRL  *string `json:"amount_brl"`
}

// Recommendation representa o DTO público de recomendação.
type Recommendation struct {
	ID              string    `json:"id"`
	RecommendedDate string    `json:"recommended_date"`
	Notes           string    `json:"notes"`
	Status          string    `json:"status"`
	CreatedByName   string    `json:"created_by_name"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Items           []Item    `json:"items"`
}

// ItemInput representa um item recebido para criação.
type ItemInput struct {
	Operation  string  `json:"operation"`
	AssetClass string  `json:"asset_class"`
	Asset      string  `json:"asset"`
	TargetType string  `json:"target_type"`
	AmountBRL  *string `json:"amount_brl"`
}

// CreateInput representa o payload de criação de recomendação.
type CreateInput struct {
	RecommendedDate string      `json:"recommended_date"`
	Notes           string      `json:"notes"`
	Items           []ItemInput `json:"items"`
}

// IsValidStatus indica se status é um dos valores canônicos.
func IsValidStatus(status string) bool {
	return status == StatusPending || status == StatusExecuted || status == StatusDiscarded
}

// IsValidOperation indica se op é um dos valores canônicos.
func IsValidOperation(op string) bool {
	return op == OperationBuy || op == OperationSell
}

// NormalizeAssetClass converte a classe informada para sua forma canônica.
func NormalizeAssetClass(raw string) (string, bool) {
	canonical, ok := assetClassMap[strings.ToLower(strings.TrimSpace(raw))]
	return canonical, ok
}

// ParseAmountBRL valida um valor monetário positivo em formato decimal canônico (até 2 casas) usando math/big.Rat.
func ParseAmountBRL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if !canonicalDecimalRe.MatchString(s) {
		return "", fmt.Errorf("%w: valor monetário inválido", ErrInvalidInput)
	}
	rat, ok := new(big.Rat).SetString(s)
	if !ok || rat.Sign() <= 0 {
		return "", fmt.Errorf("%w: valor monetário deve ser maior que zero", ErrInvalidInput)
	}
	if rat.Cmp(maxAmountBRL) > 0 {
		return "", fmt.Errorf("%w: valor monetário excede o limite máximo permitido", ErrInvalidInput)
	}
	return rat.FloatString(2), nil
}

// ValidateCreateInput valida e normaliza uma recomendação antes da persistência.
func ValidateCreateInput(in CreateInput) (CreateInput, error) {
	dateStr := strings.TrimSpace(in.RecommendedDate)
	if len(dateStr) != len("2006-01-02") {
		return CreateInput{}, fmt.Errorf("%w: data da recomendação inválida", ErrInvalidInput)
	}
	if _, err := time.Parse("2006-01-02", dateStr); err != nil {
		return CreateInput{}, fmt.Errorf("%w: data da recomendação inválida", ErrInvalidInput)
	}
	if len(in.Items) == 0 {
		return CreateInput{}, fmt.Errorf("%w: informe ao menos um item", ErrInvalidInput)
	}

	items := make([]ItemInput, 0, len(in.Items))
	for i, it := range in.Items {
		op := strings.TrimSpace(it.Operation)
		if !IsValidOperation(op) {
			return CreateInput{}, fmt.Errorf("%w: item %d com operação inválida", ErrInvalidInput, i+1)
		}
		assetClass, ok := NormalizeAssetClass(it.AssetClass)
		if !ok {
			return CreateInput{}, fmt.Errorf("%w: item %d com classe de ativo inválida", ErrInvalidInput, i+1)
		}
		asset := strings.TrimSpace(it.Asset)
		if asset == "" {
			return CreateInput{}, fmt.Errorf("%w: item %d sem ativo/ticker", ErrInvalidInput, i+1)
		}
		targetType := strings.TrimSpace(it.TargetType)

		var amountBRL *string
		switch op {
		case OperationBuy:
			if targetType != TargetAmount || it.AmountBRL == nil {
				return CreateInput{}, fmt.Errorf("%w: item %d de compra exige valor em reais", ErrInvalidInput, i+1)
			}
			parsed, err := ParseAmountBRL(*it.AmountBRL)
			if err != nil {
				return CreateInput{}, fmt.Errorf("%w: item %d com valor inválido", ErrInvalidInput, i+1)
			}
			amountBRL = &parsed
		case OperationSell:
			switch targetType {
			case TargetTotal:
				if it.AmountBRL != nil {
					return CreateInput{}, fmt.Errorf("%w: item %d de venda total não deve informar valor", ErrInvalidInput, i+1)
				}
			case TargetAmount:
				if it.AmountBRL == nil {
					return CreateInput{}, fmt.Errorf("%w: item %d exige valor em reais", ErrInvalidInput, i+1)
				}
				parsed, err := ParseAmountBRL(*it.AmountBRL)
				if err != nil {
					return CreateInput{}, fmt.Errorf("%w: item %d com valor inválido", ErrInvalidInput, i+1)
				}
				amountBRL = &parsed
			default:
				return CreateInput{}, fmt.Errorf("%w: item %d com alvo inválido", ErrInvalidInput, i+1)
			}
		}

		items = append(items, ItemInput{
			Operation:  op,
			AssetClass: assetClass,
			Asset:      asset,
			TargetType: targetType,
			AmountBRL:  amountBRL,
		})
	}

	return CreateInput{
		RecommendedDate: dateStr,
		Notes:           strings.TrimSpace(in.Notes),
		Items:           items,
	}, nil
}
