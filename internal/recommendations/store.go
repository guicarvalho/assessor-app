package recommendations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Store abstrai a persistência de recomendações.
type Store interface {
	List(ctx context.Context, status string) ([]Recommendation, error)
	Create(ctx context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error)
	UpdateStatus(ctx context.Context, id, status string) (Recommendation, error)
	Delete(ctx context.Context, id string) error
}

// SQLStore implementa Store usando PostgreSQL (*sql.DB).
type SQLStore struct {
	db *sql.DB
}

// NewSQLStore cria um repositório PostgreSQL de recomendações.
func NewSQLStore(db *sql.DB) *SQLStore {
	return &SQLStore{db: db}
}

func (s *SQLStore) List(ctx context.Context, status string) ([]Recommendation, error) {
	status = strings.TrimSpace(status)
	if status != "" && !IsValidStatus(status) {
		return nil, fmt.Errorf("%w: status inválido", ErrInvalidInput)
	}

	var rows *sql.Rows
	var err error
	if status == "" {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, to_char(recommended_date, 'YYYY-MM-DD'), notes, status, created_by_name, created_at, updated_at
			   FROM recommendations
			  ORDER BY recommended_date DESC, created_at DESC, id DESC`,
		)
	} else {
		rows, err = s.db.QueryContext(
			ctx,
			`SELECT id, to_char(recommended_date, 'YYYY-MM-DD'), notes, status, created_by_name, created_at, updated_at
			   FROM recommendations
			  WHERE status = $1
			  ORDER BY recommended_date DESC, created_at DESC, id DESC`,
			status,
		)
	}
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	recs := []Recommendation{}
	idxByID := make(map[string]int)
	ids := []string{}
	for rows.Next() {
		var r Recommendation
		if err := rows.Scan(&r.ID, &r.RecommendedDate, &r.Notes, &r.Status, &r.CreatedByName, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.CreatedAt = r.CreatedAt.UTC()
		r.UpdatedAt = r.UpdatedAt.UTC()
		r.Items = []Item{}
		idxByID[r.ID] = len(recs)
		ids = append(ids, r.ID)
		recs = append(recs, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return recs, nil
	}

	itemRows, err := s.db.QueryContext(
		ctx,
		`SELECT recommendation_id, id, operation, asset_class, asset, target_type, amount_brl::text
		   FROM recommendation_items
		  WHERE recommendation_id = ANY($1)
		  ORDER BY recommendation_id, position ASC`,
		ids,
	)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var recID string
		var it Item
		var amount sql.NullString
		if err := itemRows.Scan(&recID, &it.ID, &it.Operation, &it.AssetClass, &it.Asset, &it.TargetType, &amount); err != nil {
			return nil, err
		}
		if amount.Valid {
			v := amount.String
			it.AmountBRL = &v
		}
		if idx, ok := idxByID[recID]; ok {
			recs[idx].Items = append(recs[idx].Items, it)
		}
	}
	if err := itemRows.Err(); err != nil {
		return nil, err
	}
	return recs, nil
}

func (s *SQLStore) Create(ctx context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error) {
	valid, err := ValidateCreateInput(in)
	if err != nil {
		return Recommendation{}, err
	}
	createdByName = strings.TrimSpace(createdByName)
	if createdByName == "" {
		return Recommendation{}, fmt.Errorf("%w: autor obrigatório", ErrInvalidInput)
	}

	var authorID sql.NullString
	if trimmed := strings.TrimSpace(createdByUserID); trimmed != "" {
		authorID = sql.NullString{String: trimmed, Valid: true}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Recommendation{}, err
	}
	defer tx.Rollback()

	var rec Recommendation
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO recommendations (recommended_date, notes, status, created_by_user_id, created_by_name)
		 VALUES ($1::date, $2, $3, $4, $5)
		 RETURNING id, to_char(recommended_date, 'YYYY-MM-DD'), notes, status, created_by_name, created_at, updated_at`,
		valid.RecommendedDate, valid.Notes, StatusPending, authorID, createdByName,
	).Scan(&rec.ID, &rec.RecommendedDate, &rec.Notes, &rec.Status, &rec.CreatedByName, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return Recommendation{}, mapPGError(err)
	}
	rec.CreatedAt = rec.CreatedAt.UTC()
	rec.UpdatedAt = rec.UpdatedAt.UTC()
	rec.Items = make([]Item, 0, len(valid.Items))

	for pos, it := range valid.Items {
		var amount sql.NullString
		if it.AmountBRL != nil {
			amount = sql.NullString{String: *it.AmountBRL, Valid: true}
		}
		var saved Item
		var savedAmount sql.NullString
		err := tx.QueryRowContext(
			ctx,
			`INSERT INTO recommendation_items (recommendation_id, position, operation, asset_class, asset, target_type, amount_brl)
			 VALUES ($1, $2, $3, $4, $5, $6, $7::numeric)
			 RETURNING id, operation, asset_class, asset, target_type, amount_brl::text`,
			rec.ID, pos, it.Operation, it.AssetClass, it.Asset, it.TargetType, amount,
		).Scan(&saved.ID, &saved.Operation, &saved.AssetClass, &saved.Asset, &saved.TargetType, &savedAmount)
		if err != nil {
			return Recommendation{}, mapPGError(err)
		}
		if savedAmount.Valid {
			v := savedAmount.String
			saved.AmountBRL = &v
		}
		rec.Items = append(rec.Items, saved)
	}

	if err := tx.Commit(); err != nil {
		return Recommendation{}, err
	}
	return rec, nil
}

func (s *SQLStore) UpdateStatus(ctx context.Context, id, status string) (Recommendation, error) {
	id = strings.TrimSpace(id)
	status = strings.TrimSpace(status)
	if id == "" || !IsValidStatus(status) {
		return Recommendation{}, ErrInvalidInput
	}

	var rec Recommendation
	err := s.db.QueryRowContext(
		ctx,
		`UPDATE recommendations
		    SET status = $2, updated_at = now()
		  WHERE id = $1
		  RETURNING id, to_char(recommended_date, 'YYYY-MM-DD'), notes, status, created_by_name, created_at, updated_at`,
		id, status,
	).Scan(&rec.ID, &rec.RecommendedDate, &rec.Notes, &rec.Status, &rec.CreatedByName, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Recommendation{}, ErrNotFound
		}
		return Recommendation{}, mapPGError(err)
	}
	rec.CreatedAt = rec.CreatedAt.UTC()
	rec.UpdatedAt = rec.UpdatedAt.UTC()

	items, err := s.listItems(ctx, rec.ID)
	if err != nil {
		return Recommendation{}, err
	}
	rec.Items = items
	return rec, nil
}

func (s *SQLStore) Delete(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return ErrInvalidInput
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM recommendations WHERE id = $1`, id)
	if err != nil {
		return mapPGError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *SQLStore) listItems(ctx context.Context, recID string) ([]Item, error) {
	rows, err := s.db.QueryContext(
		ctx,
		`SELECT id, operation, asset_class, asset, target_type, amount_brl::text
		   FROM recommendation_items
		  WHERE recommendation_id = $1
		  ORDER BY position ASC`,
		recID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []Item{}
	for rows.Next() {
		var it Item
		var amount sql.NullString
		if err := rows.Scan(&it.ID, &it.Operation, &it.AssetClass, &it.Asset, &it.TargetType, &amount); err != nil {
			return nil, err
		}
		if amount.Valid {
			v := amount.String
			it.AmountBRL = &v
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "22P02", "22003":
			return ErrInvalidInput
		}
	}
	return err
}
