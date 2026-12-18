package csvimport

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"assessor/internal/brazildate"
)

var decimal = regexp.MustCompile(`^[0-9]+(,[0-9]+)?$`)
var currency = regexp.MustCompile(`^[A-Z]{3}$`)

func Read(input io.Reader) ([][]string, error) {
	reader := csv.NewReader(input)
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if err := ValidateRows(rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// ValidateRows validates header and data rows (including rows[0]) and normalizes classe in-place.
func ValidateRows(rows [][]string) error {
	if len(rows) < 2 {
		return errors.New("arquivo vazio")
	}
	columns := map[string]int{}
	for i, h := range rows[0] {
		if !utf8.ValidString(h) {
			return errors.New("UTF-8 inválido")
		}
		if _, ok := columns[h]; ok {
			return fmt.Errorf("coluna duplicada: %s", h)
		}
		columns[h] = i
	}
	required := []string{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado"}
	for _, h := range required {
		if _, ok := columns[h]; !ok {
			return fmt.Errorf("coluna ausente: %s", h)
		}
	}
	seen := map[string]bool{}
	classifications := map[string]string{}
	classes := map[string]string{
		"ações":               "ações",
		"fiis":                "FIIs",
		"etfs":                "ETFs",
		"etfs internacionais": "ETFs internacionais",
		"etfs us":             "ETFs internacionais",
		"cdbs":                "CDBs",
		"títulos públicos": "títulos públicos",
		"fundos":           "fundos",
		"stocks":           "stocks",
		"reits":            "REITs",
		"bonds":            "bonds",
		"treasuries":       "bonds",
		"outros":           "outros",
	}
	var base string
	for i, row := range rows[1:] {
		fail := func(s string) error { return fmt.Errorf("linha %d: %s", i+2, s) }
		if len(row) != len(rows[0]) {
			return fail("quantidade de colunas inválida")
		}
		for j := range row {
			row[j] = strings.TrimSpace(row[j])
		}
		for _, v := range row {
			if !utf8.ValidString(v) {
				return fail("UTF-8 inválido")
			}
		}
		for _, h := range required {
			if strings.TrimSpace(row[columns[h]]) == "" {
				return fail("campo obrigatório: " + h)
			}
		}
		date := row[columns["data_base"]]
		d, e := time.Parse("2006-01-02", date)
		if e != nil || date > brazildate.Now().Format("2006-01-02") || d.IsZero() {
			return fail("data inválida")
		}
		if base != "" && date != base {
			return fail("datas diferentes")
		}
		base = date
		key := strings.Join([]string{row[columns["instituicao"]], row[columns["conta"]], row[columns["ativo_id"]]}, "\x00")
		if seen[key] {
			return fail("posição duplicada")
		}
		seen[key] = true
		normalized, ok := classes[strings.ToLower(strings.TrimSpace(row[columns["classe"]]))]
		if !ok {
			return fail("classe inválida")
		}
		row[columns["classe"]] = normalized
		assetID := row[columns["ativo_id"]]
		classification := row[columns["classe"]]
		if previous, ok := classifications[assetID]; ok && previous != classification {
			return fail("classificação conflitante")
		}
		classifications[assetID] = classification
		if !currency.MatchString(row[columns["moeda"]]) {
			return fail("moeda inválida")
		}
		for _, h := range []string{"valor_mercado", "quantidade", "preco_medio"} {
			if j, ok := columns[h]; ok && row[j] != "" && !decimal.MatchString(row[j]) {
				return fail("decimal inválido: " + h)
			}
		}
	}
	return nil
}
