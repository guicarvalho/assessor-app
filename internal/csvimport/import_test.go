package csvimport

import (
	"strings"
	"testing"
)

func TestValidation(t *testing.T) {
	header := "data_base;instituicao;conta;ativo_id;ativo;classe;moeda;valor_mercado\n"
	row := "2020-01-01;BTG;principal;ABC;Ativo;ações;BRL;300,00\n"
	for _, tt := range []struct {
		name, data string
		valid      bool
	}{
		{"datas mistas", header + row + strings.Replace(strings.Replace(row, "2020-01-01", "2020-01-02", 1), ";principal;", ";outra;", 1), false}, {"opcionais", strings.TrimSuffix(header, "\n") + ";emissor;pais;quantidade;preco_medio\n" + strings.TrimSuffix(row, "\n") + ";;;;\n", true}, {"duplicado com espaços", header + row + strings.Replace(row, ";BTG;", "; BTG ;", 1), false},
		{"vazio", "", false}, {"valido", header + row, true}, {"classe com inicial maiúscula", header + strings.Replace(row, ";ações;", ";Ações;", 1), true}, {"duplicado", header + row + row, false}, {"classe conflitante", header + row + strings.Replace(strings.Replace(row, ";principal;", ";outra;", 1), ";ações;", ";FIIs;", 1), false}, {"data futura", header + strings.Replace(row, "2020-01-01", "9999-01-01", 1), false}, {"valor invalido", header + strings.Replace(row, "300,00", "-1", 1), false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Read(strings.NewReader(tt.data))
			if (err == nil) != tt.valid {
				t.Fatalf("erro = %v", err)
			}
		})
	}
}

func TestValidateRows(t *testing.T) {
	baseHeader := []string{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado"}
	fullHeader := append(append([]string{}, baseHeader...), "emissor", "pais", "quantidade", "preco_medio")

	makeRow := func(overrides map[string]string) []string {
		vals := map[string]string{
			"data_base":     "2020-01-01",
			"instituicao":   "BTG",
			"conta":         "principal",
			"ativo_id":      "ABC",
			"ativo":         "Ativo",
			"classe":        "ações",
			"moeda":         "BRL",
			"valor_mercado": "300,00",
		}
		for k, v := range overrides {
			vals[k] = v
		}
		row := make([]string, len(baseHeader))
		for i, col := range baseHeader {
			row[i] = vals[col]
		}
		return row
	}

	t.Run("valido com opcionais", func(t *testing.T) {
		rows := [][]string{
			fullHeader,
			{"2020-01-01", "BTG", "principal", "ABC", "Ativo", "ações", "BRL", "300,00", "Emissor X", "BR", "10", "30,00"},
		}
		if err := ValidateRows(rows); err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
	})

	t.Run("normaliza classe in-place", func(t *testing.T) {
		rows := [][]string{
			baseHeader,
			makeRow(map[string]string{"classe": "  fiis  "}),
		}
		if err := ValidateRows(rows); err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if got := rows[1][5]; got != "FIIs" {
			t.Fatalf("classe normalizada = %q, esperado %q", got, "FIIs")
		}
	})

	t.Run("aceita e normaliza categorias americanas", func(t *testing.T) {
		for _, tc := range []struct {
			input string
			want  string
		}{
			{"Stocks", "stocks"},
			{"reits", "REITs"},
			{"Bonds", "bonds"},
			{"Treasuries", "bonds"},
			{"etfs internacionais", "ETFs internacionais"},
			{"ETFs US", "ETFs internacionais"},
		} {
			rows := [][]string{
				baseHeader,
				makeRow(map[string]string{"classe": tc.input, "moeda": "USD"}),
			}
			if err := ValidateRows(rows); err != nil {
				t.Fatalf("classe %q retornou erro inesperado: %v", tc.input, err)
			}
			if got := rows[1][5]; got != tc.want {
				t.Fatalf("classe %q normalizada = %q, esperado %q", tc.input, got, tc.want)
			}
		}
	})

	for _, col := range baseHeader {
		t.Run("campo obrigatorio vazio: "+col, func(t *testing.T) {
			rows := [][]string{
				baseHeader,
				makeRow(map[string]string{col: "   "}),
			}
			if err := ValidateRows(rows); err == nil {
				t.Fatalf("esperado erro para campo obrigatório %s vazio", col)
			}
		})
	}

	cases := []struct {
		name  string
		rows  [][]string
		valid bool
	}{
		{"vazio", nil, false},
		{"apenas cabecalho", [][]string{baseHeader}, false},
		{"coluna ausente", [][]string{{"data_base", "instituicao"}, {"2020-01-01", "BTG"}}, false},
		{"coluna duplicada", [][]string{{"data_base", "data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado"}, {"2020-01-01", "2020-01-01", "BTG", "principal", "ABC", "Ativo", "ações", "BRL", "300,00"}}, false},
		{"utf8 invalido cabecalho", [][]string{{"data_base", "\xff", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado"}, makeRow(nil)}, false},
		{"utf8 invalido linha", [][]string{baseHeader, makeRow(map[string]string{"ativo": "\xff"})}, false},
		{"data formato invalido", [][]string{baseHeader, makeRow(map[string]string{"data_base": "01/01/2020"})}, false},
		{"data futura", [][]string{baseHeader, makeRow(map[string]string{"data_base": "9999-01-01"})}, false},
		{"datas mistas", [][]string{baseHeader, makeRow(nil), makeRow(map[string]string{"data_base": "2020-01-02", "conta": "outra"})}, false},
		{"moeda invalida", [][]string{baseHeader, makeRow(map[string]string{"moeda": "br"})}, false},
		{"classe invalida", [][]string{baseHeader, makeRow(map[string]string{"classe": "cripto"})}, false},
		{"valor_mercado invalido", [][]string{baseHeader, makeRow(map[string]string{"valor_mercado": "300.00"})}, false},
		{"quantidade invalida", [][]string{fullHeader, {"2020-01-01", "BTG", "principal", "ABC", "Ativo", "ações", "BRL", "300,00", "", "", "-5", ""}}, false},
		{"preco_medio invalido", [][]string{fullHeader, {"2020-01-01", "BTG", "principal", "ABC", "Ativo", "ações", "BRL", "300,00", "", "", "", "abc"}}, false},
		{"duplicado com espacos", [][]string{baseHeader, makeRow(nil), makeRow(map[string]string{"instituicao": " BTG "})}, false},
		{"classe conflitante", [][]string{baseHeader, makeRow(nil), makeRow(map[string]string{"conta": "outra", "classe": "etfs"})}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateRows(tc.rows)
			if (err == nil) != tc.valid {
				t.Fatalf("ValidateRows() erro = %v, esperado valid=%v", err, tc.valid)
			}
		})
	}
}
