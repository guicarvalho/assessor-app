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
