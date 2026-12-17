package exchange

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Rate struct {
	Currency      string  `json:"currency"`
	Value         *string `json:"value"`
	Source        string  `json:"source"`
	EffectiveDate *string `json:"effective_date"`
}

type Client struct {
	HTTP    *http.Client
	BaseURL string
}

// Latest consulta a série PTAX em blocos anuais até encontrar cotação elegível.
func (c Client) Latest(ctx context.Context, currency string, date time.Time) (Rate, error) {
	r := Rate{Currency: currency, Source: "Banco Central - PTAX"}
	if currency == "BRL" {
		v, d := "1", date.Format("2006-01-02")
		r.Value = &v
		r.EffectiveDate = &d
		return r, nil
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	base := c.BaseURL
	if base == "" {
		base = "https://olinda.bcb.gov.br/olinda/servico/PTAX/versao/v1/odata"
	}
	for end := date; end.Year() >= 1984; {
		start := end.AddDate(-1, 0, 1)
		if start.Year() < 1984 {
			start = time.Date(1984, 1, 1, 0, 0, 0, 0, time.UTC)
		}
		endpoint := fmt.Sprintf("%s/CotacaoMoedaPeriodo(moeda=@moeda,dataInicial=@dataInicial,dataFinalCotacao=@dataFinalCotacao)", base)
		q := url.Values{"@moeda": {"'" + currency + "'"}, "@dataInicial": {"'" + start.Format("01-02-2006") + "'"}, "@dataFinalCotacao": {"'" + end.Format("01-02-2006") + "'"}, "$format": {"json"}, "$orderby": {"dataHoraCotacao desc"}, "$top": {"1"}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+strings.ReplaceAll(q.Encode(), "+", "%20"), nil)
		if err != nil {
			return r, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return r, err
		}
		var body struct {
			Value []struct {
				Sale json.Number `json:"cotacaoVenda"`
				Date string      `json:"dataHoraCotacao"`
			} `json:"value"`
		}
		dec := json.NewDecoder(resp.Body)
		dec.UseNumber()
		err = dec.Decode(&body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return r, fmt.Errorf("PTAX HTTP %d", resp.StatusCode)
		}
		if err != nil {
			return r, err
		}
		if len(body.Value) > 0 {
			v := body.Value[0].Sale.String()
			n, ok := new(big.Rat).SetString(v)
			if !ok || n.Sign() <= 0 {
				return r, fmt.Errorf("cotação PTAX inválida")
			}
			d := body.Value[0].Date
			if len(d) < 10 {
				return r, fmt.Errorf("data PTAX inválida")
			}
			d = d[:10]
			r.Value = &v
			r.EffectiveDate = &d
			return r, nil
		}
		end = start.AddDate(0, 0, -1)
	}
	return r, nil
}
