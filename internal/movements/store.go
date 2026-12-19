package movements

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

// ErrInvalidInput indica parâmetros de filtro ou entrada inválidos.
var ErrInvalidInput = errors.New("entrada inválida")

// ListFilter define os filtros opcionais para consulta de movimentações.
type ListFilter struct {
	From  string
	To    string
	Type  string
	Asset string
}

// ListResult agrupa as movimentações filtradas, o total de proventos e os tickers disponíveis.
type ListResult struct {
	Movements      []Movement `json:"movements"`
	IncomeTotalBRL string     `json:"income_total_brl"`
	Tickers        []string   `json:"tickers"`
}

// Store abstrai a persistência de movimentações da B3.
type Store interface {
	FindExistingHashes(ctx context.Context, hashes []string) (map[string]bool, error)
	InsertBatch(ctx context.Context, movements []Movement) (int, error)
	List(ctx context.Context, filter ListFilter) (ListResult, error)
}

// SQLStore implementa Store usando PostgreSQL (*sql.DB).
type SQLStore struct {
	db *sql.DB
}

// NewSQLStore cria um repositório PostgreSQL de movimentações.
func NewSQLStore(db *sql.DB) *SQLStore {
	return &SQLStore{db: db}
}

// ValidateListFilter valida e normaliza os parâmetros de filtro de GET /api/movements.
func ValidateListFilter(f ListFilter) (ListFilter, error) {
	out := ListFilter{
		From:  strings.TrimSpace(f.From),
		To:    strings.TrimSpace(f.To),
		Type:  strings.TrimSpace(f.Type),
		Asset: strings.TrimSpace(f.Asset),
	}

	if out.From != "" {
		if !isStrictISODate(out.From) {
			return ListFilter{}, fmt.Errorf("%w: parâmetro 'from' deve estar no formato YYYY-MM-DD", ErrInvalidInput)
		}
	}
	if out.To != "" {
		if !isStrictISODate(out.To) {
			return ListFilter{}, fmt.Errorf("%w: parâmetro 'to' deve estar no formato YYYY-MM-DD", ErrInvalidInput)
		}
	}
	if out.From != "" && out.To != "" && out.From > out.To {
		return ListFilter{}, fmt.Errorf("%w: 'from' não pode ser maior que 'to'", ErrInvalidInput)
	}
	if out.Type != "" {
		switch EventType(out.Type) {
		case EventBuy, EventSell, EventIncome:
		default:
			return ListFilter{}, fmt.Errorf("%w: parâmetro 'type' inválido", ErrInvalidInput)
		}
	}
	return out, nil
}

func isStrictISODate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, err := time.Parse("2006-01-02", s)
	return err == nil && t.Format("2006-01-02") == s
}

func escapeLikePattern(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

func buildFilterWhere(f ListFilter) (string, []any) {
	var clauses []string
	var args []any

	if f.From != "" {
		args = append(args, f.From)
		clauses = append(clauses, fmt.Sprintf("movement_date >= $%d::date", len(args)))
	}
	if f.To != "" {
		args = append(args, f.To)
		clauses = append(clauses, fmt.Sprintf("movement_date <= $%d::date", len(args)))
	}
	if f.Type != "" {
		args = append(args, f.Type)
		clauses = append(clauses, fmt.Sprintf("event_type = $%d", len(args)))
	}
	if f.Asset != "" {
		args = append(args, escapeLikePattern(f.Asset))
		idx := len(args)
		clauses = append(clauses, fmt.Sprintf(`(ticker ILIKE $%d ESCAPE '\' OR product ILIKE $%d ESCAPE '\')`, idx, idx))
	}

	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

// FindExistingHashes retorna o conjunto de hashes já persistidos em b3_movements.
func (s *SQLStore) FindExistingHashes(ctx context.Context, hashes []string) (map[string]bool, error) {
	found := make(map[string]bool, len(hashes))
	if len(hashes) == 0 {
		return found, nil
	}

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT natural_key_hash FROM b3_movements WHERE natural_key_hash = ANY($1)`,
		hashes,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		found[h] = true
	}
	return found, rows.Err()
}

// InsertBatch grava movimentações em transação única ignorando duplicatas por natural_key_hash.
func (s *SQLStore) InsertBatch(ctx context.Context, movements []Movement) (int, error) {
	if len(movements) == 0 {
		return 0, nil
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	const query = `
		INSERT INTO b3_movements (
			movement_date, direction, movement_type, event_type,
			ticker, product, institution, quantity, unit_price,
			operation_value, natural_key_hash
		) VALUES (
			$1::date, $2, $3, $4,
			$5, $6, $7, $8::numeric, $9::numeric,
			$10::numeric(18,2), $11
		)
		ON CONFLICT (natural_key_hash) DO NOTHING`

	inserted := 0
	for _, m := range movements {
		var unitPrice sql.NullString
		if m.UnitPrice != nil {
			unitPrice = sql.NullString{String: *m.UnitPrice, Valid: true}
		}
		hash := m.NaturalKeyHash
		if hash == "" {
			hash = ComputeNaturalKeyHash(m)
		}
		res, err := tx.ExecContext(
			ctx,
			query,
			m.MovementDate,
			m.Direction,
			m.MovementType,
			string(m.EventType),
			m.Ticker,
			m.Product,
			m.Institution,
			m.Quantity,
			unitPrice,
			m.OperationValue,
			hash,
		)
		if err != nil {
			log.Printf("movements: insert row failed date=%s ticker=%s event_type=%s err=%v",
				m.MovementDate, m.Ticker, m.EventType, err)
			return 0, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			log.Printf("movements: insert row failed date=%s ticker=%s event_type=%s err=%v",
				m.MovementDate, m.Ticker, m.EventType, err)
			return 0, err
		}
		inserted += int(affected)
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

// List consulta movimentações com filtros combinados, soma de proventos e lista completa de tickers.
func (s *SQLStore) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	valid, err := ValidateListFilter(filter)
	if err != nil {
		return ListResult{}, err
	}

	where, args := buildFilterWhere(valid)

	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, to_char(movement_date, 'YYYY-MM-DD'), direction, movement_type, event_type,
		        ticker, product, institution, quantity::text, unit_price::text, operation_value::text
		   FROM b3_movements`+where+`
		  ORDER BY movement_date DESC, id DESC`,
		args...,
	)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()

	result := ListResult{
		Movements:      []Movement{},
		IncomeTotalBRL: "0.00",
		Tickers:        []string{},
	}

	for rows.Next() {
		var m Movement
		var eventType string
		var unitPrice sql.NullString
		if err := rows.Scan(
			&m.ID,
			&m.MovementDate,
			&m.Direction,
			&m.MovementType,
			&eventType,
			&m.Ticker,
			&m.Product,
			&m.Institution,
			&m.Quantity,
			&unitPrice,
			&m.OperationValue,
		); err != nil {
			return ListResult{}, err
		}
		m.EventType = EventType(eventType)
		if unitPrice.Valid {
			v := unitPrice.String
			m.UnitPrice = &v
		}
		result.Movements = append(result.Movements, m)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, err
	}

	incomeWhere := where
	if incomeWhere == "" {
		incomeWhere = " WHERE event_type = 'income'"
	} else {
		incomeWhere += " AND event_type = 'income'"
	}
	if err := s.db.QueryRowContext(
		ctx,
		`SELECT COALESCE(SUM(operation_value), 0)::numeric(18,2)::text FROM b3_movements`+incomeWhere,
		args...,
	).Scan(&result.IncomeTotalBRL); err != nil {
		return ListResult{}, err
	}

	tickerRows, err := s.db.QueryContext(
		ctx,
		`SELECT DISTINCT ticker FROM b3_movements ORDER BY ticker ASC`,
	)
	if err != nil {
		return ListResult{}, err
	}
	defer tickerRows.Close()

	for tickerRows.Next() {
		var tk string
		if err := tickerRows.Scan(&tk); err != nil {
			return ListResult{}, err
		}
		result.Tickers = append(result.Tickers, tk)
	}
	if err := tickerRows.Err(); err != nil {
		return ListResult{}, err
	}

	return result, nil
}
