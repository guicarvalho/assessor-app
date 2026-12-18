package store

import (
	"context"
	"database/sql"
	"errors"
)

var ErrConflict = errors.New("carteira alterada desde a revisão")
var ErrReplacement = errors.New("substituição requer confirmação")

type Position struct {
	Institution, Account, AssetID, Asset, Class, Currency, MarketValue string
	Issuer, Country, Quantity, AveragePrice                            *string
}
type Rate struct {
	Currency, Source     string
	Value, EffectiveDate *string
}

// Confirm publica uma revisão integral sob bloqueio transacional por data.
func Confirm(ctx context.Context, db *sql.DB, date, hash string, expectedVersion int64, replace bool, positions []Position, rates []Rate) (err error) {
	return savePortfolio(ctx, db, date, hash, expectedVersion, replace, false, positions, rates)
}

// Append adiciona ou atualiza posições e taxas em uma data existente sem remover outros bancos/contas.
func Append(ctx context.Context, db *sql.DB, date, hash string, expectedVersion int64, positions []Position, rates []Rate) (err error) {
	return savePortfolio(ctx, db, date, hash, expectedVersion, false, true, positions, rates)
}

func savePortfolio(ctx context.Context, db *sql.DB, date, hash string, expectedVersion int64, replace, appendMode bool, positions []Position, rates []Rate) (err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, date); err != nil {
		return err
	}
	var version int64
	var oldHash string
	err = tx.QueryRowContext(ctx, `SELECT version, content_hash FROM portfolio_snapshots WHERE data_base=$1`, date).Scan(&version, &oldHash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if version != expectedVersion {
		return ErrConflict
	}
	if !appendMode && version > 0 && oldHash == hash {
		return tx.Commit()
	}
	if !appendMode && version > 0 && !replace {
		return ErrReplacement
	}
	if appendMode && version > 0 {
		if _, err = tx.ExecContext(ctx, `UPDATE portfolio_snapshots SET content_hash=$2, version=version+1 WHERE data_base=$1`, date, hash); err != nil {
			return err
		}
	} else {
		if version > 0 {
			if _, err = tx.ExecContext(ctx, `DELETE FROM portfolio_snapshots WHERE data_base=$1`, date); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO portfolio_snapshots (data_base, content_hash, version) VALUES ($1,$2,$3)`, date, hash, version+1); err != nil {
			return err
		}
	}
	for _, p := range positions {
		_, err = tx.ExecContext(ctx, `INSERT INTO portfolio_positions (data_base,institution,account,asset_id,asset,class,currency,market_value,issuer,country,quantity,average_price) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
			ON CONFLICT (data_base, institution, account, asset_id) DO UPDATE SET
				asset = EXCLUDED.asset,
				class = EXCLUDED.class,
				currency = EXCLUDED.currency,
				market_value = EXCLUDED.market_value,
				issuer = EXCLUDED.issuer,
				country = EXCLUDED.country,
				quantity = EXCLUDED.quantity,
				average_price = EXCLUDED.average_price`, date, p.Institution, p.Account, p.AssetID, p.Asset, p.Class, p.Currency, p.MarketValue, p.Issuer, p.Country, p.Quantity, p.AveragePrice)
		if err != nil {
			return err
		}
	}
	for _, r := range rates {
		_, err = tx.ExecContext(ctx, `INSERT INTO historical_rates (data_base,currency,rate,source,effective_date) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (data_base, currency) DO UPDATE SET
				rate = EXCLUDED.rate,
				source = EXCLUDED.source,
				effective_date = EXCLUDED.effective_date`, date, r.Currency, r.Value, r.Source, r.EffectiveDate)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Dates lista datas confirmadas da mais recente para a mais antiga.
func Dates(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT to_char(data_base, 'YYYY-MM-DD') FROM portfolio_snapshots ORDER BY data_base DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	dates := []string{}
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			return nil, err
		}
		dates = append(dates, date)
	}
	return dates, rows.Err()
}

// Load lê posições e taxas já confirmadas para uma data.
func Load(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, date string) ([]Position, []Rate, error) {
	rows, err := db.QueryContext(ctx, `SELECT institution, account, asset_id, asset, class, currency, market_value::text, issuer, country, quantity::text, average_price::text FROM portfolio_positions WHERE data_base=$1 ORDER BY asset_id COLLATE "C", institution, account`, date)
	if err != nil {
		return nil, nil, err
	}
	positions := []Position{}
	for rows.Next() {
		var p Position
		if err = rows.Scan(&p.Institution, &p.Account, &p.AssetID, &p.Asset, &p.Class, &p.Currency, &p.MarketValue, &p.Issuer, &p.Country, &p.Quantity, &p.AveragePrice); err != nil {
			rows.Close()
			return nil, nil, err
		}
		positions = append(positions, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, nil, err
	}
	rows, err = db.QueryContext(ctx, `SELECT currency, source, rate::text, to_char(effective_date,'YYYY-MM-DD') FROM historical_rates WHERE data_base=$1 ORDER BY currency`, date)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	rates := []Rate{}
	for rows.Next() {
		var r Rate
		if err = rows.Scan(&r.Currency, &r.Source, &r.Value, &r.EffectiveDate); err != nil {
			return nil, nil, err
		}
		rates = append(rates, r)
	}
	return positions, rates, rows.Err()
}
