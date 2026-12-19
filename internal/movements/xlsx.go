package movements

import (
	"fmt"
	"io"
	"log"
	"math/big"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

// RequiredHeaders lista as 8 colunas obrigatórias do extrato de Movimentação da B3.
var RequiredHeaders = []string{
	"Entrada/Saída",
	"Data",
	"Movimentação",
	"Produto",
	"Instituição",
	"Quantidade",
	"Preço unitário",
	"Valor da Operação",
}

// NewEmptyTotals inicializa o mapa de totais por tipo de evento com zeros.
func NewEmptyTotals() map[EventType]TypeTotal {
	return map[EventType]TypeTotal{
		EventBuy:    {Count: 0, TotalBRL: "0.00"},
		EventSell:   {Count: 0, TotalBRL: "0.00"},
		EventIncome: {Count: 0, TotalBRL: "0.00"},
	}
}

// ComputeTotals calcula contagens e somas exatas em BRL por tipo de evento.
func ComputeTotals(movements []Movement) map[EventType]TypeTotal {
	totals := NewEmptyTotals()
	sums := map[EventType]*big.Rat{
		EventBuy:    new(big.Rat),
		EventSell:   new(big.Rat),
		EventIncome: new(big.Rat),
	}
	counts := map[EventType]int{}

	for _, m := range movements {
		counts[m.EventType]++
		if r, err := parseRat(m.OperationValue); err == nil {
			if sum, ok := sums[m.EventType]; ok {
				sum.Add(sum, r)
			}
		}
	}

	for _, et := range []EventType{EventBuy, EventSell, EventIncome} {
		totals[et] = TypeTotal{
			Count:    counts[et],
			TotalBRL: sums[et].FloatString(2),
		}
	}
	return totals
}

// ParseXLSX valida e processa a primeira aba do arquivo .xlsx padrão de Movimentação da B3.
func ParseXLSX(filename string, r io.Reader) (ParseResult, error) {
	if !strings.EqualFold(filepath.Ext(strings.TrimSpace(filename)), ".xlsx") {
		return ParseResult{}, fmt.Errorf("arquivo deve estar no formato .xlsx")
	}

	f, err := excelize.OpenReader(r, excelize.Options{
		UnzipSizeLimit:    32 << 20,
		UnzipXMLSizeLimit: 16 << 20,
	})
	if err != nil {
		return ParseResult{}, fmt.Errorf("arquivo .xlsx inválido ou corrompido: %w", err)
	}
	defer f.Close()

	sheetName := f.GetSheetName(0)
	if sheetName == "" {
		return ParseResult{}, fmt.Errorf("arquivo .xlsx sem abas")
	}

	rows, err := f.GetRows(sheetName)
	if err != nil {
		return ParseResult{}, fmt.Errorf("erro ao ler aba %q: %w", sheetName, err)
	}
	if len(rows) == 0 {
		return ParseResult{}, fmt.Errorf("planilha vazia: cabeçalhos obrigatórios ausentes")
	}

	headerIdx := make(map[string]int, len(rows[0]))
	for i, cell := range rows[0] {
		name := strings.TrimSpace(cell)
		if name != "" {
			if _, exists := headerIdx[name]; !exists {
				headerIdx[name] = i
			}
		}
	}

	var missing []string
	for _, req := range RequiredHeaders {
		if _, ok := headerIdx[req]; !ok {
			missing = append(missing, req)
		}
	}
	if len(missing) > 0 {
		return ParseResult{}, fmt.Errorf("colunas obrigatórias ausentes: %s", strings.Join(missing, ", "))
	}

	cellAt := func(row []string, header string) string {
		idx := headerIdx[header]
		if idx < 0 || idx >= len(row) {
			return ""
		}
		return row[idx]
	}

	result := ParseResult{
		Movements: make([]Movement, 0),
		Summary: ImportSummary{
			TotalsByType: NewEmptyTotals(),
		},
	}
	seenHashes := make(map[string]struct{})
	unsupportedByType := make(map[string]int)

	for i := 1; i < len(rows); i++ {
		row := rows[i]
		if isBlankRow(row) {
			continue
		}

		raw := RawRow{
			Direction:      cellAt(row, "Entrada/Saída"),
			Date:           cellAt(row, "Data"),
			MovementType:   cellAt(row, "Movimentação"),
			Product:        cellAt(row, "Produto"),
			Institution:    cellAt(row, "Instituição"),
			Quantity:       cellAt(row, "Quantidade"),
			UnitPrice:      cellAt(row, "Preço unitário"),
			OperationValue: cellAt(row, "Valor da Operação"),
		}

		m, supported, err := BuildMovement(raw)
		if err != nil {
			log.Printf("movements: parse row failed filename=%q row=%d movement_type=%q product=%q err=%v",
				filename, i+1, strings.TrimSpace(raw.MovementType), strings.TrimSpace(raw.Product), err)
			return ParseResult{}, fmt.Errorf("linha %d inválida: %w", i+1, err)
		}
		if !supported {
			result.Summary.UnsupportedCount++
			unsupportedByType[strings.TrimSpace(raw.MovementType)]++
			continue
		}
		if _, dup := seenHashes[m.NaturalKeyHash]; dup {
			result.Summary.DuplicateCount++
			continue
		}
		seenHashes[m.NaturalKeyHash] = struct{}{}
		result.Movements = append(result.Movements, m)
	}

	result.Summary.NewCount = len(result.Movements)
	result.Summary.TotalsByType = ComputeTotals(result.Movements)
	if len(unsupportedByType) > 0 {
		log.Printf("movements: unsupported rows ignored filename=%q total=%d breakdown=%v",
			filename, result.Summary.UnsupportedCount, unsupportedByType)
	}
	return result, nil
}

func isBlankRow(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}
