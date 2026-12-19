package movements

import (
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

var testHeaders = []string{
	"Entrada/Saída",
	"Data",
	"Movimentação",
	"Produto",
	"Instituição",
	"Quantidade",
	"Preço unitário",
	"Valor da Operação",
}

func buildTestXLSX(t *testing.T, headers []string, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	sheet := f.GetSheetName(0)
	if headers != nil {
		for col, h := range headers {
			cell, err := excelize.CoordinatesToCellName(col+1, 1)
			if err != nil {
				t.Fatalf("CoordinatesToCellName: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, h); err != nil {
				t.Fatalf("SetCellValue header: %v", err)
			}
		}
	}
	for rIdx, row := range rows {
		for cIdx, val := range row {
			cell, err := excelize.CoordinatesToCellName(cIdx+1, rIdx+2)
			if err != nil {
				t.Fatalf("CoordinatesToCellName: %v", err)
			}
			if err := f.SetCellValue(sheet, cell, val); err != nil {
				t.Fatalf("SetCellValue row: %v", err)
			}
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	return buf.Bytes()
}

func TestParseXLSXValidAndSummary(t *testing.T) {
	rows := [][]any{
		// Compra
		{"Credito", "10/03/2026", "Transferência - Liquidação", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "XP INVESTIMENTOS CCTVM S/A", "100", "35,50", "3.550,00"},
		// Venda
		{"Debito", "12/03/2026", "Transferência - Liquidação", "VALE3 - VALE S.A.", "XP INVESTIMENTOS CCTVM S/A", "50", "62,01", "3.100,50"},
		// Dividendo (com unit_price "-")
		{"Credito", "15/03/2026", "Dividendo", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "XP INVESTIMENTOS CCTVM S/A", "100", "-", "125,00"},
		// JCP
		{"Credito", "16/03/2026", "Juros Sobre Capital Próprio", "ITUB4 - ITAU UNIBANCO HOLDING S.A.", "CLEAR CORRETORA", "200", "0,50", "100,00"},
		// Rendimento
		{"Credito", "17/03/2026", "Rendimento", "HGLG11 - CSHG LOGÍSTICA FII", "XP INVESTIMENTOS CCTVM S/A", "10", "1,10", "11,00"},
		// Duplicata exata da compra acima (intra-arquivo)
		{"Credito", "10/03/2026", "Transferência - Liquidação", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "XP INVESTIMENTOS CCTVM S/A", "100", "35,50", "3.550,00"},
		// Eventos não suportados
		{"Credito", "18/03/2026", "Bonificação em Ativos", "ITUB4 - ITAU UNIBANCO HOLDING S.A.", "CLEAR CORRETORA", "10", "-", "0,00"},
		{"Credito", "19/03/2026", "Desdobramento", "VALE3 - VALE S.A.", "XP INVESTIMENTOS CCTVM S/A", "50", "-", "0,00"},
		// Linha em branco deve ser ignorada
		{"", "", "", "", "", "", "", ""},
	}

	data := buildTestXLSX(t, testHeaders, rows)
	res, err := ParseXLSX("movimentacoes.xlsx", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseXLSX unexpected error: %v", err)
	}

	if len(res.Movements) != 5 {
		t.Fatalf("len(Movements) = %d, want 5", len(res.Movements))
	}
	if res.Summary.NewCount != 5 {
		t.Errorf("NewCount = %d, want 5", res.Summary.NewCount)
	}
	if res.Summary.DuplicateCount != 1 {
		t.Errorf("DuplicateCount = %d, want 1", res.Summary.DuplicateCount)
	}
	if res.Summary.UnsupportedCount != 2 {
		t.Errorf("UnsupportedCount = %d, want 2", res.Summary.UnsupportedCount)
	}

	buy := res.Summary.TotalsByType[EventBuy]
	if buy.Count != 1 || buy.TotalBRL != "3550.00" {
		t.Errorf("TotalsByType[buy] = %+v, want {Count:1 TotalBRL:3550.00}", buy)
	}
	sell := res.Summary.TotalsByType[EventSell]
	if sell.Count != 1 || sell.TotalBRL != "3100.50" {
		t.Errorf("TotalsByType[sell] = %+v, want {Count:1 TotalBRL:3100.50}", sell)
	}
	income := res.Summary.TotalsByType[EventIncome]
	if income.Count != 3 || income.TotalBRL != "236.00" {
		t.Errorf("TotalsByType[income] = %+v, want {Count:3 TotalBRL:236.00}", income)
	}

	// Verificar unit_price nil no dividendo com "-"
	if res.Movements[2].UnitPrice != nil {
		t.Errorf("dividend UnitPrice = %v, want nil", *res.Movements[2].UnitPrice)
	}
}

func TestParseXLSXRejectsInvalidFiles(t *testing.T) {
	t.Run("extensao nao xlsx", func(t *testing.T) {
		_, err := ParseXLSX("extrato.csv", strings.NewReader("a,b,c"))
		if err == nil {
			t.Fatal("expected error for .csv extension")
		}
	})

	t.Run("arquivo corrompido", func(t *testing.T) {
		_, err := ParseXLSX("extrato.xlsx", strings.NewReader("nao eh um zip valido"))
		if err == nil {
			t.Fatal("expected error for corrupted xlsx")
		}
	})

	t.Run("planilha vazia", func(t *testing.T) {
		data := buildTestXLSX(t, nil, nil)
		_, err := ParseXLSX("vazio.xlsx", bytes.NewReader(data))
		if err == nil {
			t.Fatal("expected error for empty workbook")
		}
	})

	t.Run("colunas obrigatorias ausentes", func(t *testing.T) {
		missingHeaders := []string{"Entrada/Saída", "Data", "Movimentação", "Produto"}
		data := buildTestXLSX(t, missingHeaders, nil)
		_, err := ParseXLSX("incompleto.xlsx", bytes.NewReader(data))
		if err == nil {
			t.Fatal("expected error for missing required columns")
		}
		if !strings.Contains(err.Error(), "Instituição") {
			t.Errorf("error %q should mention missing column", err.Error())
		}
	})

	t.Run("erro de dado em linha suportada", func(t *testing.T) {
		rows := [][]any{
			{"Credito", "data-invalida", "Dividendo", "PETR4 - PETROBRAS", "XP", "10", "1,00", "10,00"},
		}
		data := buildTestXLSX(t, testHeaders, rows)
		_, err := ParseXLSX("ruins.xlsx", bytes.NewReader(data))
		if err == nil {
			t.Fatal("expected error for invalid date in supported row")
		}
		if !strings.Contains(err.Error(), "linha 2") {
			t.Errorf("error %q should include row number", err.Error())
		}
	})
}

func TestParseXLSXReorderedColumns(t *testing.T) {
	headers := []string{
		"Valor da Operação",
		"Preço unitário",
		"Quantidade",
		"Instituição",
		"Produto",
		"Movimentação",
		"Data",
		"Entrada/Saída",
	}
	rows := [][]any{
		{"125,00", "1,25", "100", "XP INVESTIMENTOS", "PETR4 - PETROBRAS", "Dividendo", "15/03/2026", "Credito"},
	}
	data := buildTestXLSX(t, headers, rows)
	res, err := ParseXLSX("reordered.xlsx", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseXLSX unexpected error: %v", err)
	}
	if len(res.Movements) != 1 || res.Movements[0].Ticker != "PETR4" || res.Movements[0].OperationValue != "125.00" {
		t.Fatalf("unexpected parsed movement: %+v", res.Movements)
	}
}
