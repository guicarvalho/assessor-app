package movements

import (
	"testing"
)

func TestExtractTicker(t *testing.T) {
	tests := []struct {
		name    string
		product string
		want    string
	}{
		{"acao com descricao", "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS", "PETR4"},
		{"fii com descricao", "HGLG11 - CSHG LOGÍSTICA FII", "HGLG11"},
		{"sem separador", "TESOURO SELIC 2029", "TESOURO SELIC 2029"},
		{"com espacos extras", "  VALE3   - VALE S.A.  ", "VALE3"},
		{"hifen sem espacos", "BBAS3-ON - BANCO DO BRASIL", "BBAS3-ON"},
		{"vazio", "   ", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ExtractTicker(tt.product)
			if got != tt.want {
				t.Errorf("ExtractTicker(%q) = %q, want %q", tt.product, got, tt.want)
			}
		})
	}
}

func TestClassifyEvent(t *testing.T) {
	tests := []struct {
		name         string
		movementType string
		direction    string
		wantType     EventType
		wantOK       bool
		wantErr      bool
	}{
		{"compra", "Transferência - Liquidação", "Credito", EventBuy, true, false},
		{"venda", "Transferência - Liquidação", "Debito", EventSell, true, false},
		{"compra com acento", "Transferência - Liquidação", "Crédito", EventBuy, true, false},
		{"venda com acento", "Transferência - Liquidação", "Débito", EventSell, true, false},
		{"transferencia direcao invalida", "Transferência - Liquidação", "Outro", "", false, true},
		{"dividendo", "Dividendo", "Credito", EventIncome, true, false},
		{"jcp", "Juros Sobre Capital Próprio", "Credito", EventIncome, true, false},
		{"rendimento", "Rendimento", "Credito", EventIncome, true, false},
		{"bonificacao ignorada", "Bonificação em Ativos", "Credito", "", false, false},
		{"desdobramento ignorado", "Desdobramento", "Credito", "", false, false},
		{"atualizacao ignorada", "Atualização", "Credito", "", false, false},
		{"fracao ignorada", "Fração em Ativos", "Credito", "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotType, gotOK, err := ClassifyEvent(tt.movementType, tt.direction)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ClassifyEvent(%q, %q) err = %v, wantErr %v", tt.movementType, tt.direction, err, tt.wantErr)
			}
			if gotOK != tt.wantOK || gotType != tt.wantType {
				t.Errorf("ClassifyEvent(%q, %q) = (%q, %v), want (%q, %v)", tt.movementType, tt.direction, gotType, gotOK, tt.wantType, tt.wantOK)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"br dd/mm/yyyy", "15/03/2026", "2026-03-15", false},
		{"iso yyyy-mm-dd", "2026-03-15", "2026-03-15", false},
		{"com espacos", "  02/01/2025  ", "2025-01-02", false},
		{"excel serial 2026-03-15", "46096", "2026-03-15", false},
		{"excel serial com fracao", "46096.5", "2026-03-15", false},
		{"data invalida", "32/01/2026", "", true},
		{"vazio", "", "", true},
		{"texto invalido", "amanha", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseDate(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseDate(%q) err = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDate(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseDecimal(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{"inteiro", "100", "100", false},
		{"br milhar e decimal", "1.234,56", "1234.56", false},
		{"br zeros a direita", "10,50", "10.5", false},
		{"br com R$", "R$ 1.250,00", "1250", false},
		{"us milhar e decimal", "1,234.56", "1234.56", false},
		{"us decimal simples", "1.25", "1.25", false},
		{"us zeros a direita", "100.00", "100", false},
		{"negativo br", "-12,50", "-12.5", false},
		{"zero", "0,00", "0", false},
		{"vazio", "", "", true},
		{"hifen", "-", "", true},
		{"invalido", "abc", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseDecimal(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseDecimal(%q) err = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("ParseDecimal(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestParseOptionalDecimal(t *testing.T) {
	for _, empty := range []string{"", "  ", "-", "—", "–"} {
		got, err := ParseOptionalDecimal(empty)
		if err != nil {
			t.Fatalf("ParseOptionalDecimal(%q) unexpected err = %v", empty, err)
		}
		if got != nil {
			t.Errorf("ParseOptionalDecimal(%q) = %q, want nil", empty, *got)
		}
	}

	got, err := ParseOptionalDecimal("1,2500")
	if err != nil {
		t.Fatalf("ParseOptionalDecimal(1,2500) err = %v", err)
	}
	if got == nil || *got != "1.25" {
		t.Errorf("ParseOptionalDecimal(1,2500) = %v, want \"1.25\"", got)
	}
}

func TestBuildMovementAndNaturalKeyHash(t *testing.T) {
	rowBR := RawRow{
		Date:           "15/03/2026",
		Direction:      "Credito",
		MovementType:   "Dividendo",
		Product:        "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
		Institution:    "XP INVESTIMENTOS CCTVM S/A",
		Quantity:       "100,00",
		UnitPrice:      "1,2500",
		OperationValue: "125,00",
	}
	rowUS := RawRow{
		Date:           " 2026-03-15 ",
		Direction:      " Credito ",
		MovementType:   " Dividendo ",
		Product:        " PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS ",
		Institution:    " XP INVESTIMENTOS CCTVM S/A ",
		Quantity:       "100",
		UnitPrice:      "1.25",
		OperationValue: "125.00",
	}

	m1, ok1, err1 := BuildMovement(rowBR)
	if err1 != nil || !ok1 {
		t.Fatalf("BuildMovement(rowBR) = (%+v, %v, %v)", m1, ok1, err1)
	}
	m2, ok2, err2 := BuildMovement(rowUS)
	if err2 != nil || !ok2 {
		t.Fatalf("BuildMovement(rowUS) = (%+v, %v, %v)", m2, ok2, err2)
	}

	if m1.EventType != EventIncome {
		t.Errorf("EventType = %q, want %q", m1.EventType, EventIncome)
	}
	if m1.Ticker != "PETR4" {
		t.Errorf("Ticker = %q, want PETR4", m1.Ticker)
	}
	if m1.Product != "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS" {
		t.Errorf("Product = %q, not preserved", m1.Product)
	}
	if m1.OperationValue != "125.00" {
		t.Errorf("OperationValue = %q, want 125.00", m1.OperationValue)
	}
	if m1.UnitPrice == nil || *m1.UnitPrice != "1.25" {
		t.Errorf("UnitPrice = %v, want 1.25", m1.UnitPrice)
	}
	if len(m1.NaturalKeyHash) != 64 {
		t.Errorf("NaturalKeyHash len = %d, want 64 hex chars", len(m1.NaturalKeyHash))
	}
	if m1.NaturalKeyHash != m2.NaturalKeyHash {
		t.Errorf("equivalent rows produced different hashes: %s != %s", m1.NaturalKeyHash, m2.NaturalKeyHash)
	}

	// Nil unit_price via "" e "-" devem gerar o mesmo hash
	rowEmpty := rowUS
	rowEmpty.UnitPrice = ""
	rowDash := rowUS
	rowDash.UnitPrice = "-"
	mEmpty, ok, err := BuildMovement(rowEmpty)
	if err != nil || !ok {
		t.Fatalf("BuildMovement(rowEmpty) err=%v ok=%v", err, ok)
	}
	mDash, ok, err := BuildMovement(rowDash)
	if err != nil || !ok {
		t.Fatalf("BuildMovement(rowDash) err=%v ok=%v", err, ok)
	}
	if mEmpty.UnitPrice != nil || mDash.UnitPrice != nil {
		t.Fatalf("expected nil unit_price for empty/dash")
	}
	if mEmpty.NaturalKeyHash != mDash.NaturalKeyHash {
		t.Errorf("empty and dash unit_price produced different hashes")
	}
	if mEmpty.NaturalKeyHash == m1.NaturalKeyHash {
		t.Errorf("nil and non-nil unit_price produced the same hash")
	}

	// Evento não suportado deve ser ignorado sem erro
	rowUnsupported := rowBR
	rowUnsupported.MovementType = "Bonificação em Ativos"
	_, ok, err = BuildMovement(rowUnsupported)
	if err != nil || ok {
		t.Errorf("unsupported event = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}
