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
	if len(rows) < 2 {
		return nil, errors.New("arquivo vazio")
	}
	columns := map[string]int{}
	for i, h := range rows[0] {
		if !utf8.ValidString(h) {
			return nil, errors.New("UTF-8 inválido")
		}
		if _, ok := columns[h]; ok {
			return nil, fmt.Errorf("coluna duplicada: %s", h)
		}
		columns[h] = i
	}
	required := []string{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado"}
	for _, h := range required {
		if _, ok := columns[h]; !ok {
			return nil, fmt.Errorf("coluna ausente: %s", h)
		}
	}
	seen := map[string]bool{}
	classifications := map[string]string{}
	var base string
	for i, row := range rows[1:] {
		for j := range row {
			row[j] = strings.TrimSpace(row[j])
		}
		fail := func(s string) ([][]string, error) { return nil, fmt.Errorf("linha %d: %s", i+2, s) }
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
		classes := map[string]string{"ações": "ações", "fiis": "FIIs", "etfs": "ETFs", "cdbs": "CDBs", "títulos públicos": "títulos públicos", "fundos": "fundos", "outros": "outros"}
		if normalized, ok := classes[strings.ToLower(strings.TrimSpace(row[columns["classe"]]))]; ok {
			row[columns["classe"]] = normalized
		}
		assetID := row[columns["ativo_id"]]
		classification := row[columns["classe"]]
		if previous, ok := classifications[assetID]; ok && previous != classification {
			return fail("classificação conflitante")
		}
		classifications[assetID] = classification
		if !currency.MatchString(row[columns["moeda"]]) {
			return fail("moeda inválida")
		}
		switch row[columns["classe"]] {
		case "ações", "FIIs", "ETFs", "CDBs", "títulos públicos", "fundos", "outros":
		default:
			return fail("classe inválida")
		}
		for _, h := range []string{"valor_mercado", "quantidade", "preco_medio"} {
			if j, ok := columns[h]; ok && row[j] != "" && !decimal.MatchString(row[j]) {
				return fail("decimal inválido: " + h)
			}
		}
	}
	return rows, nil
}
