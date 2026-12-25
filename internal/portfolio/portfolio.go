package portfolio

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"assessor/internal/brazildate"
	"assessor/internal/exchange"
	"assessor/internal/money"
	"assessor/internal/store"
)

type Result struct {
	Version  int64           `json:"-"`
	Status   string          `json:"status"`
	DataBase *string         `json:"data_base"`
	Mode     string          `json:"mode"`
	Rates    []exchange.Rate `json:"rates"`
	Warnings []Warning       `json:"warnings"`
	Data     *Data           `json:"data"`
}
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Data struct {
	TotalBRL         *string    `json:"total_brl"`
	KnownSubtotalBRL string     `json:"known_subtotal_brl"`
	Complete         bool       `json:"complete"`
	Groups           []Group    `json:"groups"`
	Positions        []Position `json:"positions"`
}
type Group struct {
	Dimension string  `json:"dimension"`
	Label     string  `json:"label"`
	ValueBRL  string  `json:"value_brl"`
	Percent   *string `json:"percent"`
}
type Original struct {
	Currency string `json:"currency"`
	Value    string `json:"value_original"`
}
type Account struct {
	Institution   string  `json:"institution"`
	Account       string  `json:"account"`
	Currency      string  `json:"currency"`
	Quantity      *string `json:"quantity"`
	AveragePrice  *string `json:"average_price"`
	ValueOriginal string  `json:"value_original"`
	ValueBRL      *string `json:"value_brl"`
}
type Position struct {
	AssetID        string     `json:"asset_id"`
	Asset          string     `json:"asset"`
	Class          string     `json:"class"`
	Issuer         *string    `json:"issuer"`
	Country        *string    `json:"country"`
	OriginalValues []Original `json:"original_values"`
	ValueBRL       *string    `json:"value_brl"`
	Accounts       []Account  `json:"accounts"`
}

// RateClient consulta a cotação mais recente de uma moeda.
type RateClient interface {
	Latest(ctx context.Context, currency string, date time.Time) (exchange.Rate, error)
}

func amount(v string) *big.Rat {
	x, ok := new(big.Rat).SetString(v)
	if !ok {
		return new(big.Rat)
	}
	return x
}
func str(v *big.Rat) string { return v.FloatString(2) }
func Read(ctx context.Context, db *sql.DB, date string, client RateClient) (Result, error) {
	mode := "historical"
	if date == "" {
		mode = "current"
	}
	result := Result{Status: "not_found", Mode: mode, Rates: []exchange.Rate{}, Warnings: []Warning{}}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	dates, err := store.Dates(ctx, tx)
	if err != nil {
		return result, err
	}
	if len(dates) == 0 {
		return result, nil
	}
	if date == "" {
		date = dates[0]
	}
	found := false
	for _, d := range dates {
		if d == date {
			found = true
		}
	}
	if !found {
		return result, nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT version FROM portfolio_snapshots WHERE data_base=$1`, date).Scan(&result.Version); err != nil {
		return result, err
	}
	rows, historical, err := store.Load(ctx, tx, date)
	if err != nil {
		return result, err
	}
	if err := tx.Commit(); err != nil {
		return result, err
	}
	result.Status = "ok"
	result.DataBase = &date
	rates := map[string]exchange.Rate{}
	for _, r := range historical {
		rates[r.Currency] = exchange.Rate{Currency: r.Currency, Value: r.Value, Source: r.Source, EffectiveDate: r.EffectiveDate}
	}
	if mode == "current" {
		fetched := map[string]bool{}
		for _, p := range rows {
			if fetched[p.Currency] {
				continue
			}
			r, e := client.Latest(ctx, p.Currency, brazildate.Now())
			if e != nil {
				r = exchange.Rate{Currency: p.Currency, Source: "Banco Central - PTAX"}
			}
			rates[p.Currency] = r
			fetched[p.Currency] = true
		}
	}
	keys := make([]string, 0, len(rates))
	for k := range rates {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		r := rates[k]
		result.Rates = append(result.Rates, r)
		if r.Value == nil {
			result.Warnings = append(result.Warnings, Warning{"rate_missing", fmt.Sprintf("Cotação de %s indisponível", k)})
		} else if mode == "current" && r.EffectiveDate != nil && *r.EffectiveDate < brazildate.Now().Format("2006-01-02") {
			result.Warnings = append(result.Warnings, Warning{"rate_stale", fmt.Sprintf("Cotação de %s anterior a hoje", k)})
		}
	}
	if date < brazildate.Now().Format("2006-01-02") {
		result.Warnings = append(result.Warnings, Warning{"balance_stale", "Saldos anteriores a hoje"})
	}
	data := &Data{Complete: true, Groups: []Group{}, Positions: []Position{}}
	result.Data = data
	total := new(big.Rat)
	byAsset := map[string]*Position{}
	originals := map[string]map[string]*big.Rat{}
	scales := map[string]map[string]int{}
	groups := map[string]*big.Rat{}
	for _, p := range rows {
		pos := byAsset[p.AssetID]
		if pos == nil {
			pos = &Position{AssetID: p.AssetID, Asset: p.Asset, Class: p.Class, Issuer: p.Issuer, Country: p.Country, OriginalValues: []Original{}, Accounts: []Account{}}
			byAsset[p.AssetID] = pos
			originals[p.AssetID] = map[string]*big.Rat{}
			scales[p.AssetID] = map[string]int{}
		}
		if originals[p.AssetID][p.Currency] == nil {
			originals[p.AssetID][p.Currency] = new(big.Rat)
		}
		originals[p.AssetID][p.Currency].Add(originals[p.AssetID][p.Currency], amount(p.MarketValue))
		if parts := strings.SplitN(p.MarketValue, ".", 2); len(parts) == 2 && len(parts[1]) > scales[p.AssetID][p.Currency] {
			scales[p.AssetID][p.Currency] = len(parts[1])
		}
		a := Account{Institution: p.Institution, Account: p.Account, Currency: p.Currency, Quantity: p.Quantity, AveragePrice: p.AveragePrice, ValueOriginal: p.MarketValue}
		rate := rates[p.Currency]
		if rate.Value == nil {
			data.Complete = false
		} else {
			v, e := money.Convert(p.MarketValue, *rate.Value)
			if e != nil {
				return result, e
			}
			a.ValueBRL = &v
			total.Add(total, amount(v))
			for dim, label := range map[string]string{"classe": p.Class, "instituicao": p.Institution, "moeda": p.Currency, "emissor": optional(p.Issuer), "pais": optional(p.Country)} {
				k := dim + "\x00" + label
				if groups[k] == nil {
					groups[k] = new(big.Rat)
				}
				groups[k].Add(groups[k], amount(v))
			}
		}
		pos.Accounts = append(pos.Accounts, a)
	}
	for _, p := range byAsset {
		sum := new(big.Rat)
		complete := true
		for _, a := range p.Accounts {
			if a.ValueBRL == nil {
				complete = false
			} else {
				sum.Add(sum, amount(*a.ValueBRL))
			}
		}
		if complete {
			v := str(sum)
			p.ValueBRL = &v
		}
		for currency, v := range originals[p.AssetID] {
			p.OriginalValues = append(p.OriginalValues, Original{currency, v.FloatString(scales[p.AssetID][currency])})
		}
		sort.Slice(p.OriginalValues, func(i, j int) bool { return p.OriginalValues[i].Currency < p.OriginalValues[j].Currency })
		data.Positions = append(data.Positions, *p)
	}
	sort.Slice(data.Positions, func(i, j int) bool { return data.Positions[i].AssetID < data.Positions[j].AssetID })
	data.KnownSubtotalBRL = str(total)
	if data.Complete {
		v := str(total)
		data.TotalBRL = &v
	}
	for k, v := range groups {
		split := 0
		for k[split] != 0 {
			split++
		}
		g := Group{Dimension: k[:split], Label: k[split+1:], ValueBRL: str(v)}
		if data.Complete && total.Sign() > 0 {
			p := new(big.Rat).Mul(new(big.Rat).Quo(v, total), big.NewRat(100, 1)).FloatString(2)
			g.Percent = &p
		}
		data.Groups = append(data.Groups, g)
	}
	sort.Slice(data.Groups, func(i, j int) bool {
		if data.Groups[i].Dimension == data.Groups[j].Dimension {
			return data.Groups[i].Label < data.Groups[j].Label
		}
		return data.Groups[i].Dimension < data.Groups[j].Dimension
	})
	return result, nil
}
func optional(v *string) string {
	if v == nil || *v == "" {
		return "Não informado"
	}
	return *v
}
