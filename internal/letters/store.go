package letters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"assessor/internal/auth"
	"github.com/jackc/pgx/v5/pgconn"
)

// Store abstrai a persistência de cartas mensais e anexos PDF.
type Store interface {
	List(ctx context.Context, filter ListFilter) (ListResult, error)
	GetByID(ctx context.Context, id string, includeDrafts bool) (LetterDetail, error)
	GetByCompetence(ctx context.Context, competence string) (*CompetenceLetter, error)
	MarkOwnerRead(ctx context.Context, id string) (LetterDetail, error)
	Create(ctx context.Context, in SaveInput, authorUserID, authorName string) (LetterDetail, error)
	Update(ctx context.Context, id string, in SaveInput) (LetterDetail, error)
	Delete(ctx context.Context, id string) (string, error)
	UpsertPDFMeta(ctx context.Context, letterID, filename, objectKey string, sizeBytes int) (LetterPDF, string, error)
	GetPDFMeta(ctx context.Context, letterID string, includeDrafts bool) (LetterPDFMeta, error)
	DeletePDFMeta(ctx context.Context, letterID string) (string, error)
}

// SQLStore implementa Store usando PostgreSQL (*sql.DB) sem cache em memória.
type SQLStore struct {
	db *sql.DB
}

// NewSQLStore cria um repositório PostgreSQL de cartas mensais.
func NewSQLStore(db *sql.DB) *SQLStore {
	return &SQLStore{db: db}
}

func (s *SQLStore) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	status := strings.TrimSpace(filter.Status)
	if !IsValidFilterStatus(status) {
		return ListResult{}, fmt.Errorf("%w: filtro de situação inválido", ErrInvalidInput)
	}
	if status == "" {
		status = FilterStatusAll
	}
	if filter.Year != nil && (*filter.Year < 1900 || *filter.Year > 9999) {
		return ListResult{}, fmt.Errorf("%w: ano inválido", ErrInvalidInput)
	}

	includeDrafts := filter.Role == auth.RoleManager
	summaryYear := time.Now().UTC().Year()
	if filter.Year != nil {
		summaryYear = *filter.Year
	}

	summary, err := s.querySummary(ctx, summaryYear, includeDrafts)
	if err != nil {
		return ListResult{}, err
	}

	availableYears, err := s.queryAvailableYears(ctx, includeDrafts)
	if err != nil {
		return ListResult{}, err
	}

	highlighted, err := s.queryHighlightedUnread(ctx)
	if err != nil {
		return ListResult{}, err
	}

	items := []LetterSummary{}
	if includeDrafts || status != FilterStatusDraft {
		items, err = s.queryLetters(ctx, filter.Year, status, includeDrafts)
		if err != nil {
			return ListResult{}, err
		}
	}

	return ListResult{
		Letters:           items,
		HighlightedUnread: highlighted,
		Summary:           summary,
		AvailableYears:    availableYears,
	}, nil
}

func (s *SQLStore) querySummary(ctx context.Context, year int, includeDrafts bool) (SummaryKPIs, error) {
	yearStr := fmt.Sprintf("%04d", year)
	var (
		publishedInYear int
		latestPub       sql.NullTime
		unreadCount     int
		latestUnread    sql.NullString
		draftCount      int
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT
			COUNT(*) FILTER (WHERE status = 'published' AND LEFT(competence, 4) = $1),
			MAX(published_at) FILTER (WHERE status = 'published'),
			COUNT(*) FILTER (WHERE status = 'published' AND owner_read_at IS NULL),
			MAX(competence) FILTER (WHERE status = 'published' AND owner_read_at IS NULL),
			COUNT(*) FILTER (WHERE status = 'draft')
		   FROM manager_letters`,
		yearStr,
	).Scan(&publishedInYear, &latestPub, &unreadCount, &latestUnread, &draftCount)
	if err != nil {
		return SummaryKPIs{}, mapPGError(err)
	}

	out := SummaryKPIs{
		Year:            year,
		PublishedInYear: publishedInYear,
		UnreadCount:     unreadCount,
	}
	if latestPub.Valid {
		t := latestPub.Time.UTC()
		out.LatestPublishedAt = &t
	}
	if latestUnread.Valid {
		c := latestUnread.String
		out.LatestUnreadCompetence = &c
	}
	if includeDrafts {
		dc := draftCount
		out.DraftCount = &dc
	}
	return out, nil
}

func (s *SQLStore) queryAvailableYears(ctx context.Context, includeDrafts bool) ([]int, error) {
	query := `SELECT DISTINCT CAST(LEFT(competence, 4) AS integer) AS yr FROM manager_letters`
	if !includeDrafts {
		query += ` WHERE status = 'published'`
	}
	query += ` ORDER BY yr DESC`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	years := []int{}
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		years = append(years, y)
	}
	return years, rows.Err()
}

func (s *SQLStore) queryHighlightedUnread(ctx context.Context) (*LetterSummary, error) {
	row := s.db.QueryRowContext(
		ctx,
		`SELECT l.id, l.competence, l.title, l.executive_summary, l.status, l.author_name,
		        l.published_at, l.owner_read_at, p.filename, p.size_bytes, l.updated_at
		   FROM manager_letters l
		   LEFT JOIN manager_letter_pdfs p ON p.letter_id = l.id
		  WHERE l.status = 'published' AND l.owner_read_at IS NULL
		  ORDER BY l.competence DESC
		  LIMIT 1`,
	)
	item, err := scanLetterSummary(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, mapPGError(err)
	}
	return &item, nil
}

func (s *SQLStore) queryLetters(ctx context.Context, year *int, status string, includeDrafts bool) ([]LetterSummary, error) {
	var where []string
	var args []any

	if !includeDrafts {
		where = append(where, "l.status = 'published'")
	}
	switch status {
	case FilterStatusUnread:
		where = append(where, "l.status = 'published' AND l.owner_read_at IS NULL")
	case FilterStatusRead:
		where = append(where, "l.status = 'published' AND l.owner_read_at IS NOT NULL")
	case FilterStatusDraft:
		where = append(where, "l.status = 'draft'")
	}
	if year != nil {
		args = append(args, fmt.Sprintf("%04d", *year))
		where = append(where, fmt.Sprintf("LEFT(l.competence, 4) = $%d", len(args)))
	}

	query := `SELECT l.id, l.competence, l.title, l.executive_summary, l.status, l.author_name,
	                 l.published_at, l.owner_read_at, p.filename, p.size_bytes, l.updated_at
	            FROM manager_letters l
	            LEFT JOIN manager_letter_pdfs p ON p.letter_id = l.id`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY l.competence DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, mapPGError(err)
	}
	defer rows.Close()

	items := []LetterSummary{}
	for rows.Next() {
		item, err := scanLetterSummary(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *SQLStore) GetByID(ctx context.Context, id string, includeDrafts bool) (LetterDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return LetterDetail{}, ErrInvalidInput
	}
	return queryDetailByID(ctx, s.db, id, includeDrafts)
}

func (s *SQLStore) GetByCompetence(ctx context.Context, competence string) (*CompetenceLetter, error) {
	competence = strings.TrimSpace(competence)
	if !IsValidCompetence(competence) {
		return nil, fmt.Errorf("%w: competência inválida", ErrInvalidInput)
	}

	var (
		out         CompetenceLetter
		publishedAt sql.NullTime
		ownerReadAt sql.NullTime
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT id, competence, title, published_at, owner_read_at
		   FROM manager_letters
		  WHERE competence = $1 AND status = 'published'`,
		competence,
	).Scan(&out.ID, &out.Competence, &out.Title, &publishedAt, &ownerReadAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, mapPGError(err)
	}
	if publishedAt.Valid {
		t := publishedAt.Time.UTC()
		out.PublishedAt = &t
	}
	if ownerReadAt.Valid {
		t := ownerReadAt.Time.UTC()
		out.OwnerReadAt = &t
	}
	return &out, nil
}

func (s *SQLStore) MarkOwnerRead(ctx context.Context, id string) (LetterDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return LetterDetail{}, ErrInvalidInput
	}

	res, err := s.db.ExecContext(
		ctx,
		`UPDATE manager_letters
		    SET owner_read_at = COALESCE(owner_read_at, now())
		  WHERE id = $1 AND status = 'published'`,
		id,
	)
	if err != nil {
		return LetterDetail{}, mapPGError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return LetterDetail{}, err
	}
	if affected == 0 {
		return LetterDetail{}, ErrNotFound
	}
	return queryDetailByID(ctx, s.db, id, false)
}

func (s *SQLStore) Create(ctx context.Context, in SaveInput, authorUserID, authorName string) (LetterDetail, error) {
	valid, err := ValidateSaveInput(in, false)
	if err != nil {
		return LetterDetail{}, err
	}
	authorName = strings.TrimSpace(authorName)
	if authorName == "" {
		return LetterDetail{}, fmt.Errorf("%w: autor obrigatório", ErrInvalidInput)
	}

	var authorID sql.NullString
	if trimmed := strings.TrimSpace(authorUserID); trimmed != "" {
		authorID = sql.NullString{String: trimmed, Valid: true}
	}

	var publishedAt any
	if valid.Status == StatusPublished {
		publishedAt = time.Now().UTC()
	}

	var id string
	err = s.db.QueryRowContext(
		ctx,
		`INSERT INTO manager_letters (
			competence, title, executive_summary, global_scenario, national_scenario,
			portfolio_strategy, status, author_user_id, author_name, published_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id`,
		valid.Competence, valid.Title, valid.ExecutiveSummary, valid.GlobalScenario,
		valid.NationalScenario, valid.PortfolioStrategy, valid.Status, authorID, authorName, publishedAt,
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return LetterDetail{}, s.buildConflictError(ctx, valid.Competence)
		}
		return LetterDetail{}, mapPGError(err)
	}

	return queryDetailByID(ctx, s.db, id, true)
}

func (s *SQLStore) Update(ctx context.Context, id string, in SaveInput) (LetterDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return LetterDetail{}, ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LetterDetail{}, err
	}
	defer tx.Rollback()

	var currentStatus string
	var hasPDF bool
	err = tx.QueryRowContext(
		ctx,
		`SELECT l.status, EXISTS(SELECT 1 FROM manager_letter_pdfs p WHERE p.letter_id = l.id)
		   FROM manager_letters l
		  WHERE l.id = $1
		    FOR UPDATE`,
		id,
	).Scan(&currentStatus, &hasPDF)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LetterDetail{}, ErrNotFound
		}
		return LetterDetail{}, mapPGError(err)
	}

	targetStatus := strings.TrimSpace(in.Status)
	if targetStatus == "" {
		targetStatus = currentStatus
	}
	if err := ValidateTransition(currentStatus, targetStatus); err != nil {
		return LetterDetail{}, err
	}
	in.Status = targetStatus

	valid, err := ValidateSaveInput(in, hasPDF)
	if err != nil {
		return LetterDetail{}, err
	}

	_, err = tx.ExecContext(
		ctx,
		`UPDATE manager_letters
		    SET competence = $2,
		        title = $3,
		        executive_summary = $4,
		        global_scenario = $5,
		        national_scenario = $6,
		        portfolio_strategy = $7,
		        status = $8,
		        published_at = CASE
		            WHEN status = 'draft' AND $8 = 'published' THEN now()
		            ELSE published_at
		        END,
		        updated_at = now()
		  WHERE id = $1`,
		id, valid.Competence, valid.Title, valid.ExecutiveSummary,
		valid.GlobalScenario, valid.NationalScenario, valid.PortfolioStrategy, valid.Status,
	)
	if err != nil {
		if isUniqueViolation(err) {
			_ = tx.Rollback()
			return LetterDetail{}, s.buildConflictError(ctx, valid.Competence)
		}
		return LetterDetail{}, mapPGError(err)
	}

	detail, err := queryDetailByID(ctx, tx, id, true)
	if err != nil {
		return LetterDetail{}, err
	}
	if err := tx.Commit(); err != nil {
		return LetterDetail{}, err
	}
	return detail, nil
}

func (s *SQLStore) Delete(ctx context.Context, id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var status string
	err = tx.QueryRowContext(ctx, `SELECT status FROM manager_letters WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", mapPGError(err)
	}
	if status == StatusPublished {
		return "", ErrImmutable
	}

	var objectKey string
	err = tx.QueryRowContext(ctx, `SELECT object_key FROM manager_letter_pdfs WHERE letter_id = $1`, id).Scan(&objectKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", mapPGError(err)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM manager_letters WHERE id = $1 AND status = 'draft'`, id)
	if err != nil {
		return "", mapPGError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if affected == 0 {
		return "", ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return objectKey, nil
}

func (s *SQLStore) UpsertPDFMeta(ctx context.Context, letterID, filename, objectKey string, sizeBytes int) (LetterPDF, string, error) {
	letterID = strings.TrimSpace(letterID)
	filename = strings.TrimSpace(filename)
	objectKey = strings.TrimSpace(objectKey)
	if letterID == "" || filename == "" || objectKey == "" || sizeBytes <= 0 || sizeBytes > MaxPDFSizeBytes {
		return LetterPDF{}, "", ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return LetterPDF{}, "", err
	}
	defer tx.Rollback()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM manager_letters WHERE id = $1 FOR UPDATE`, letterID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LetterPDF{}, "", ErrNotFound
		}
		return LetterPDF{}, "", mapPGError(err)
	}

	var oldKey string
	err = tx.QueryRowContext(ctx, `SELECT object_key FROM manager_letter_pdfs WHERE letter_id = $1 FOR UPDATE`, letterID).Scan(&oldKey)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return LetterPDF{}, "", mapPGError(err)
	}

	var meta LetterPDF
	err = tx.QueryRowContext(
		ctx,
		`INSERT INTO manager_letter_pdfs (letter_id, filename, content_type, size_bytes, object_key, uploaded_at)
		 VALUES ($1, $2, $3, $4, $5, now())
		 ON CONFLICT (letter_id) DO UPDATE SET
		     filename = EXCLUDED.filename,
		     content_type = EXCLUDED.content_type,
		     size_bytes = EXCLUDED.size_bytes,
		     object_key = EXCLUDED.object_key,
		     uploaded_at = now()
		 RETURNING filename, size_bytes, uploaded_at`,
		letterID, filename, PDFContentType, sizeBytes, objectKey,
	).Scan(&meta.Filename, &meta.SizeBytes, &meta.UploadedAt)
	if err != nil {
		return LetterPDF{}, "", mapPGError(err)
	}
	meta.UploadedAt = meta.UploadedAt.UTC()

	if _, err := tx.ExecContext(ctx, `UPDATE manager_letters SET updated_at = now() WHERE id = $1`, letterID); err != nil {
		return LetterPDF{}, "", mapPGError(err)
	}
	if err := tx.Commit(); err != nil {
		return LetterPDF{}, "", err
	}
	return meta, oldKey, nil
}

func (s *SQLStore) GetPDFMeta(ctx context.Context, letterID string, includeDrafts bool) (LetterPDFMeta, error) {
	letterID = strings.TrimSpace(letterID)
	if letterID == "" {
		return LetterPDFMeta{}, ErrInvalidInput
	}

	var (
		out    LetterPDFMeta
		status string
	)
	err := s.db.QueryRowContext(
		ctx,
		`SELECT p.filename, p.content_type, p.size_bytes, p.object_key, p.uploaded_at, l.status
		   FROM manager_letter_pdfs p
		   INNER JOIN manager_letters l ON l.id = p.letter_id
		  WHERE p.letter_id = $1`,
		letterID,
	).Scan(&out.Filename, &out.ContentType, &out.SizeBytes, &out.ObjectKey, &out.UploadedAt, &status)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LetterPDFMeta{}, ErrNotFound
		}
		return LetterPDFMeta{}, mapPGError(err)
	}
	if !includeDrafts && status == StatusDraft {
		return LetterPDFMeta{}, ErrNotFound
	}
	out.UploadedAt = out.UploadedAt.UTC()
	return out, nil
}

func (s *SQLStore) DeletePDFMeta(ctx context.Context, letterID string) (string, error) {
	letterID = strings.TrimSpace(letterID)
	if letterID == "" {
		return "", ErrInvalidInput
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var status, globalScenario, nationalScenario, portfolioStrategy string
	err = tx.QueryRowContext(
		ctx,
		`SELECT status, global_scenario, national_scenario, portfolio_strategy
		   FROM manager_letters
		  WHERE id = $1
		    FOR UPDATE`,
		letterID,
	).Scan(&status, &globalScenario, &nationalScenario, &portfolioStrategy)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", mapPGError(err)
	}

	if status == StatusPublished && !HasAnyTextSection(globalScenario, nationalScenario, portfolioStrategy) {
		return "", fmt.Errorf("%w: carta publicada sem seções de texto não pode ficar sem PDF", ErrInvalidInput)
	}

	var objectKey string
	err = tx.QueryRowContext(ctx, `DELETE FROM manager_letter_pdfs WHERE letter_id = $1 RETURNING object_key`, letterID).Scan(&objectKey)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			if err := tx.Commit(); err != nil {
				return "", err
			}
			return "", nil
		}
		return "", mapPGError(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE manager_letters SET updated_at = now() WHERE id = $1`, letterID); err != nil {
		return "", mapPGError(err)
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return objectKey, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func scanLetterSummary(sc rowScanner) (LetterSummary, error) {
	var (
		item        LetterSummary
		publishedAt sql.NullTime
		ownerReadAt sql.NullTime
		pdfFilename sql.NullString
		pdfSize     sql.NullInt64
	)
	if err := sc.Scan(
		&item.ID, &item.Competence, &item.Title, &item.ExecutiveSummary, &item.Status,
		&item.AuthorName, &publishedAt, &ownerReadAt, &pdfFilename, &pdfSize, &item.UpdatedAt,
	); err != nil {
		return LetterSummary{}, err
	}
	item.ExecutiveSummaryText = PlainText(item.ExecutiveSummary)
	item.UpdatedAt = item.UpdatedAt.UTC()
	if publishedAt.Valid {
		t := publishedAt.Time.UTC()
		item.PublishedAt = &t
	}
	if ownerReadAt.Valid {
		t := ownerReadAt.Time.UTC()
		item.OwnerReadAt = &t
	}
	if pdfFilename.Valid {
		fn := pdfFilename.String
		item.HasPDF = true
		item.PDFFilename = &fn
		item.PDFSizeBytes = int(pdfSize.Int64)
	}
	return item, nil
}

func queryDetailByID(ctx context.Context, q queryRower, id string, includeDrafts bool) (LetterDetail, error) {
	var (
		d             LetterDetail
		publishedAt   sql.NullTime
		ownerReadAt   sql.NullTime
		pdfFilename   sql.NullString
		pdfSize       sql.NullInt64
		pdfUploadedAt sql.NullTime
	)
	err := q.QueryRowContext(
		ctx,
		`SELECT l.id, l.competence, l.title, l.executive_summary, l.global_scenario,
		        l.national_scenario, l.portfolio_strategy, l.status, l.author_name,
		        l.published_at, l.owner_read_at, l.updated_at,
		        p.filename, p.size_bytes, p.uploaded_at
		   FROM manager_letters l
		   LEFT JOIN manager_letter_pdfs p ON p.letter_id = l.id
		  WHERE l.id = $1`,
		id,
	).Scan(
		&d.ID, &d.Competence, &d.Title, &d.ExecutiveSummary, &d.GlobalScenario,
		&d.NationalScenario, &d.PortfolioStrategy, &d.Status, &d.AuthorName,
		&publishedAt, &ownerReadAt, &d.UpdatedAt,
		&pdfFilename, &pdfSize, &pdfUploadedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return LetterDetail{}, ErrNotFound
		}
		return LetterDetail{}, mapPGError(err)
	}
	if !includeDrafts && d.Status == StatusDraft {
		return LetterDetail{}, ErrNotFound
	}

	d.ExecutiveSummaryText = PlainText(d.ExecutiveSummary)
	d.UpdatedAt = d.UpdatedAt.UTC()
	if publishedAt.Valid {
		t := publishedAt.Time.UTC()
		d.PublishedAt = &t
	}
	if ownerReadAt.Valid {
		t := ownerReadAt.Time.UTC()
		d.OwnerReadAt = &t
	}
	if pdfFilename.Valid {
		fn := pdfFilename.String
		d.HasPDF = true
		d.PDFFilename = &fn
		d.PDFSizeBytes = int(pdfSize.Int64)
		d.PDF = &LetterPDF{
			Filename:   fn,
			SizeBytes:  int(pdfSize.Int64),
			UploadedAt: pdfUploadedAt.Time.UTC(),
		}
	}
	return d, nil
}

func (s *SQLStore) buildConflictError(ctx context.Context, competence string) error {
	var existingID string
	_ = s.db.QueryRowContext(ctx, `SELECT id FROM manager_letters WHERE competence = $1`, competence).Scan(&existingID)
	return &ConflictError{
		ExistingID: existingID,
		Competence: competence,
	}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func mapPGError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "22P02", "22003":
			return ErrInvalidInput
		case "23503":
			return ErrNotFound
		}
	}
	return err
}
