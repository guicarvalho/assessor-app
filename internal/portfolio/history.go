package portfolio

import (
	"context"
	"database/sql"
	"encoding/json"
	"math/big"
	"net/http"
	"time"

	"assessor/internal/money"
)

type HistoryPoint struct {
	DataBase string  `json:"data_base"`
	ValueBRL *string `json:"value_brl"`
	Complete bool    `json:"complete"`
}

func HistoryHandler(db *sql.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/portfolio/history" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		before := r.URL.Query().Get("to")
		if before != "" {
			if _, err := time.Parse("2006-01-02", before); err != nil {
				http.Error(w, "Data inválida", http.StatusBadRequest)
				return
			}
		}
		points, err := ReadHistory(r.Context(), db, before)
		if err != nil {
			http.Error(w, "Não foi possível consultar o histórico", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(points)
	})
}

func ReadHistory(ctx context.Context, db *sql.DB, before string) ([]HistoryPoint, error) {
	query := `SELECT to_char(p.data_base, 'YYYY-MM-DD'), p.currency, p.market_value::text, r.rate::text
		FROM portfolio_positions p
		LEFT JOIN historical_rates r ON r.data_base=p.data_base AND r.currency=p.currency`
	args := []any{}
	if before != "" {
		query += ` WHERE p.data_base <= $1`
		args = append(args, before)
	}
	query += ` ORDER BY p.data_base, p.asset_id COLLATE "C", p.institution, p.account`
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type aggregate struct {
		date     string
		total    *big.Rat
		complete bool
	}
	aggregates := []*aggregate{}
	for rows.Next() {
		var date, currency, value string
		var rate sql.NullString
		if err := rows.Scan(&date, &currency, &value, &rate); err != nil {
			return nil, err
		}
		if len(aggregates) == 0 || aggregates[len(aggregates)-1].date != date {
			aggregates = append(aggregates, &aggregate{date: date, total: new(big.Rat), complete: true})
		}
		if currency == "BRL" {
			rate = sql.NullString{String: "1", Valid: true}
		}
		point := aggregates[len(aggregates)-1]
		if !rate.Valid {
			point.complete = false
			continue
		}
		converted, err := money.Convert(value, rate.String)
		if err != nil {
			return nil, err
		}
		point.total.Add(point.total, amount(converted))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	points := make([]HistoryPoint, 0, len(aggregates))
	for _, a := range aggregates {
		point := HistoryPoint{DataBase: a.date, Complete: a.complete}
		if a.complete {
			value := str(a.total)
			point.ValueBRL = &value
		}
		points = append(points, point)
	}
	return points, nil
}
