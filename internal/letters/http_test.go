package letters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"assessor/internal/auth"
)

type memLetter struct {
	detail LetterDetail
	pdf    *LetterPDFData
}

type memStore struct {
	letters    map[string]*memLetter
	nextID     int
	writeCalls int
}

func newMemStore() *memStore {
	return &memStore{letters: map[string]*memLetter{}}
}

func (m *memStore) seed(d LetterDetail, pdf *LetterPDFData) LetterDetail {
	if d.ID == "" {
		m.nextID++
		d.ID = fmt.Sprintf("letter-%d", m.nextID)
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = time.Now().UTC()
	}
	d.ExecutiveSummaryText = PlainText(d.ExecutiveSummary)
	if pdf != nil {
		fn := pdf.Filename
		d.HasPDF = true
		d.PDFFilename = &fn
		d.PDFSizeBytes = pdf.SizeBytes
		d.PDF = &LetterPDF{
			Filename:   pdf.Filename,
			SizeBytes:  pdf.SizeBytes,
			UploadedAt: pdf.UploadedAt,
		}
	}
	m.letters[d.ID] = &memLetter{detail: d, pdf: pdf}
	return d
}

func (m *memStore) List(_ context.Context, filter ListFilter) (ListResult, error) {
	status := strings.TrimSpace(filter.Status)
	if !IsValidFilterStatus(status) {
		return ListResult{}, fmt.Errorf("%w: filtro de situação inválido", ErrInvalidInput)
	}
	if status == "" {
		status = FilterStatusAll
	}
	includeDrafts := filter.Role == auth.RoleManager
	summaryYear := time.Now().UTC().Year()
	if filter.Year != nil {
		summaryYear = *filter.Year
	}

	var all []*memLetter
	for _, entry := range m.letters {
		all = append(all, entry)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].detail.Competence > all[j].detail.Competence
	})

	summary := SummaryKPIs{Year: summaryYear}
	draftCount := 0
	yearsSet := map[int]bool{}
	var highlighted *LetterSummary
	items := []LetterSummary{}

	yearPrefix := fmt.Sprintf("%04d-", summaryYear)
	for _, entry := range all {
		d := entry.detail
		var yr int
		_, _ = fmt.Sscanf(d.Competence[:4], "%d", &yr)
		if includeDrafts || d.Status == StatusPublished {
			yearsSet[yr] = true
		}
		if d.Status == StatusDraft {
			draftCount++
		}
		if d.Status == StatusPublished {
			if strings.HasPrefix(d.Competence, yearPrefix) {
				summary.PublishedInYear++
			}
			if d.PublishedAt != nil && (summary.LatestPublishedAt == nil || d.PublishedAt.After(*summary.LatestPublishedAt)) {
				t := *d.PublishedAt
				summary.LatestPublishedAt = &t
			}
			if d.OwnerReadAt == nil {
				summary.UnreadCount++
				if summary.LatestUnreadCompetence == nil || d.Competence > *summary.LatestUnreadCompetence {
					c := d.Competence
					summary.LatestUnreadCompetence = &c
				}
				if highlighted == nil {
					cp := d.LetterSummary
					highlighted = &cp
				}
			}
		}

		// Filtra lista
		if !includeDrafts && d.Status == StatusDraft {
			continue
		}
		if filter.Year != nil && yr != *filter.Year {
			continue
		}
		switch status {
		case FilterStatusUnread:
			if d.Status != StatusPublished || d.OwnerReadAt != nil {
				continue
			}
		case FilterStatusRead:
			if d.Status != StatusPublished || d.OwnerReadAt == nil {
				continue
			}
		case FilterStatusDraft:
			if d.Status != StatusDraft {
				continue
			}
		}
		items = append(items, d.LetterSummary)
	}
	if includeDrafts {
		dc := draftCount
		summary.DraftCount = &dc
	}

	years := make([]int, 0, len(yearsSet))
	for y := range yearsSet {
		years = append(years, y)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(years)))

	return ListResult{
		Letters:           items,
		HighlightedUnread: highlighted,
		Summary:           summary,
		AvailableYears:    years,
	}, nil
}

func (m *memStore) GetByID(_ context.Context, id string, includeDrafts bool) (LetterDetail, error) {
	entry, ok := m.letters[id]
	if !ok {
		return LetterDetail{}, ErrNotFound
	}
	if !includeDrafts && entry.detail.Status == StatusDraft {
		return LetterDetail{}, ErrNotFound
	}
	return entry.detail, nil
}

func (m *memStore) GetByCompetence(_ context.Context, competence string) (*CompetenceLetter, error) {
	if !IsValidCompetence(competence) {
		return nil, fmt.Errorf("%w: competência inválida", ErrInvalidInput)
	}
	for _, entry := range m.letters {
		if entry.detail.Competence == competence && entry.detail.Status == StatusPublished {
			return &CompetenceLetter{
				ID:          entry.detail.ID,
				Competence:  entry.detail.Competence,
				Title:       entry.detail.Title,
				PublishedAt: entry.detail.PublishedAt,
				OwnerReadAt: entry.detail.OwnerReadAt,
			}, nil
		}
	}
	return nil, nil
}

func (m *memStore) MarkOwnerRead(_ context.Context, id string) (LetterDetail, error) {
	entry, ok := m.letters[id]
	if !ok || entry.detail.Status != StatusPublished {
		return LetterDetail{}, ErrNotFound
	}
	if entry.detail.OwnerReadAt == nil {
		now := time.Now().UTC().Truncate(time.Microsecond)
		entry.detail.OwnerReadAt = &now
	}
	return entry.detail, nil
}

func (m *memStore) Create(_ context.Context, in SaveInput, _ string, authorName string) (LetterDetail, error) {
	m.writeCalls++
	valid, err := ValidateSaveInput(in, false)
	if err != nil {
		return LetterDetail{}, err
	}
	for _, entry := range m.letters {
		if entry.detail.Competence == valid.Competence {
			return LetterDetail{}, &ConflictError{ExistingID: entry.detail.ID, Competence: valid.Competence}
		}
	}
	var pubAt *time.Time
	if valid.Status == StatusPublished {
		now := time.Now().UTC()
		pubAt = &now
	}
	return m.seed(LetterDetail{
		LetterSummary: LetterSummary{
			Competence:       valid.Competence,
			Title:            valid.Title,
			ExecutiveSummary: valid.ExecutiveSummary,
			Status:           valid.Status,
			AuthorName:       authorName,
			PublishedAt:      pubAt,
			UpdatedAt:        time.Now().UTC(),
		},
		GlobalScenario:    valid.GlobalScenario,
		NationalScenario:  valid.NationalScenario,
		PortfolioStrategy: valid.PortfolioStrategy,
	}, nil), nil
}

func (m *memStore) Update(_ context.Context, id string, in SaveInput) (LetterDetail, error) {
	m.writeCalls++
	entry, ok := m.letters[id]
	if !ok {
		return LetterDetail{}, ErrNotFound
	}
	targetStatus := strings.TrimSpace(in.Status)
	if targetStatus == "" {
		targetStatus = entry.detail.Status
	}
	if err := ValidateTransition(entry.detail.Status, targetStatus); err != nil {
		return LetterDetail{}, err
	}
	in.Status = targetStatus
	valid, err := ValidateSaveInput(in, entry.pdf != nil)
	if err != nil {
		return LetterDetail{}, err
	}
	for otherID, other := range m.letters {
		if otherID != id && other.detail.Competence == valid.Competence {
			return LetterDetail{}, &ConflictError{ExistingID: otherID, Competence: valid.Competence}
		}
	}
	if entry.detail.Status == StatusDraft && valid.Status == StatusPublished {
		now := time.Now().UTC()
		entry.detail.PublishedAt = &now
	}
	entry.detail.Competence = valid.Competence
	entry.detail.Title = valid.Title
	entry.detail.ExecutiveSummary = valid.ExecutiveSummary
	entry.detail.ExecutiveSummaryText = PlainText(valid.ExecutiveSummary)
	entry.detail.GlobalScenario = valid.GlobalScenario
	entry.detail.NationalScenario = valid.NationalScenario
	entry.detail.PortfolioStrategy = valid.PortfolioStrategy
	entry.detail.Status = valid.Status
	entry.detail.UpdatedAt = time.Now().UTC()
	return entry.detail, nil
}

func (m *memStore) Delete(_ context.Context, id string) error {
	m.writeCalls++
	entry, ok := m.letters[id]
	if !ok {
		return ErrNotFound
	}
	if entry.detail.Status == StatusPublished {
		return ErrImmutable
	}
	delete(m.letters, id)
	return nil
}

func (m *memStore) PutPDF(_ context.Context, letterID, filename string, data []byte) (LetterPDF, error) {
	m.writeCalls++
	cleanName, err := ValidatePDF(filename, data)
	if err != nil {
		return LetterPDF{}, err
	}
	entry, ok := m.letters[letterID]
	if !ok {
		return LetterPDF{}, ErrNotFound
	}
	now := time.Now().UTC()
	entry.pdf = &LetterPDFData{
		Filename:    cleanName,
		ContentType: PDFContentType,
		SizeBytes:   len(data),
		Data:        append([]byte(nil), data...),
		UploadedAt:  now,
	}
	fn := cleanName
	entry.detail.HasPDF = true
	entry.detail.PDFFilename = &fn
	entry.detail.PDFSizeBytes = len(data)
	entry.detail.PDF = &LetterPDF{Filename: cleanName, SizeBytes: len(data), UploadedAt: now}
	return *entry.detail.PDF, nil
}

func (m *memStore) GetPDF(_ context.Context, letterID string, includeDrafts bool) (LetterPDFData, error) {
	entry, ok := m.letters[letterID]
	if !ok || entry.pdf == nil {
		return LetterPDFData{}, ErrNotFound
	}
	if !includeDrafts && entry.detail.Status == StatusDraft {
		return LetterPDFData{}, ErrNotFound
	}
	return *entry.pdf, nil
}

func (m *memStore) DeletePDF(_ context.Context, letterID string) error {
	m.writeCalls++
	entry, ok := m.letters[letterID]
	if !ok {
		return ErrNotFound
	}
	if entry.detail.Status == StatusPublished && !HasAnyTextSection(entry.detail.GlobalScenario, entry.detail.NationalScenario, entry.detail.PortfolioStrategy) {
		return fmt.Errorf("%w: carta publicada sem seções de texto não pode ficar sem PDF", ErrInvalidInput)
	}
	entry.pdf = nil
	entry.detail.HasPDF = false
	entry.detail.PDFFilename = nil
	entry.detail.PDFSizeBytes = 0
	entry.detail.PDF = nil
	return nil
}

type stubExtractor struct {
	result ExtractedLetter
	err    error
	calls  int
}

func (s *stubExtractor) Extract(_ context.Context, _ string, _ []byte) (ExtractedLetter, error) {
	s.calls++
	return s.result, s.err
}

func newTestLettersMux(h *HTTPHandler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/letters", h.List)
	mux.HandleFunc("GET /api/letters/{id}", h.GetByID)
	mux.HandleFunc("GET /api/letters/{first}/{second}", h.GetSubresource)
	mux.HandleFunc("POST /api/letters", h.Create)
	mux.HandleFunc("PUT /api/letters/{id}", h.Update)
	mux.HandleFunc("DELETE /api/letters/{id}", h.Delete)
	mux.HandleFunc("PUT /api/letters/{id}/pdf", h.PutPDF)
	mux.HandleFunc("DELETE /api/letters/{id}/pdf", h.DeletePDF)
	mux.HandleFunc("POST /api/letters/extract-pdf", h.ExtractPDFUpload)
	mux.HandleFunc("POST /api/letters/{id}/extract-pdf", h.ExtractPDFByID)
	return mux
}

func withUser(req *http.Request, u auth.User) *http.Request {
	return req.WithContext(auth.WithUser(req.Context(), u))
}

func makeMultipartPDF(t *testing.T, field, filename string, content []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &buf, mw.FormDataContentType()
}

func TestHTTPListFiltersAndRoleIsolation(t *testing.T) {
	store := newMemStore()
	now := time.Now().UTC()
	curYear := now.Year()
	prevYear := curYear - 1
	pubCur := now.Add(-2 * time.Hour)
	pubPrev := now.Add(-48 * time.Hour)
	readPrev := now.Add(-24 * time.Hour)

	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:               "l-cur-unread",
			Competence:       fmt.Sprintf("%04d-12", curYear),
			Title:            "Carta Atual Não Lida",
			ExecutiveSummary: "<p>Resumo atual</p>",
			Status:           StatusPublished,
			AuthorName:       "Gestor",
			PublishedAt:      &pubCur,
		},
		GlobalScenario: "<p>Global</p>",
	}, nil)
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:               "l-prev-read",
			Competence:       fmt.Sprintf("%04d-11", prevYear),
			Title:            "Carta Anterior Lida",
			ExecutiveSummary: "<p>Resumo anterior</p>",
			Status:           StatusPublished,
			AuthorName:       "Gestor",
			PublishedAt:      &pubPrev,
			OwnerReadAt:      &readPrev,
		},
		GlobalScenario: "<p>Global</p>",
	}, nil)
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:         "l-draft",
			Competence: fmt.Sprintf("%04d-01", curYear+1),
			Title:      "Rascunho Futuro",
			Status:     StatusDraft,
			AuthorName: "Gestor",
		},
	}, nil)

	mux := newTestLettersMux(NewHTTPHandler(store, nil))
	owner := auth.User{ID: "u-owner", Name: "Dono", Email: "owner@ex.com", Role: auth.RoleOwner}
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "mgr@ex.com", Role: auth.RoleManager}

	t.Run("owner without year lists all published years and omits draft_count", func(t *testing.T) {
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/letters", nil), owner)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("missing Cache-Control: no-store")
		}
		if strings.Contains(w.Body.String(), `"draft_count"`) {
			t.Fatalf("owner response must omit draft_count: %s", w.Body.String())
		}
		var res ListResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Letters) != 2 {
			t.Fatalf("letters len = %d, want 2", len(res.Letters))
		}
		if res.Summary.Year != curYear || res.Summary.PublishedInYear != 1 || res.Summary.UnreadCount != 1 {
			t.Fatalf("unexpected summary: %+v", res.Summary)
		}
		if res.HighlightedUnread == nil || res.HighlightedUnread.ID != "l-cur-unread" {
			t.Fatalf("unexpected highlighted_unread: %+v", res.HighlightedUnread)
		}
		if len(res.AvailableYears) != 2 || res.AvailableYears[0] != curYear || res.AvailableYears[1] != prevYear {
			t.Fatalf("unexpected available_years: %+v", res.AvailableYears)
		}
	})

	t.Run("owner status=draft returns empty list while keeping global summary and highlighted_unread", func(t *testing.T) {
		req := withUser(httptest.NewRequest(http.MethodGet, "/api/letters?status=draft", nil), owner)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		var res ListResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Letters) != 0 {
			t.Fatalf("letters len = %d, want 0", len(res.Letters))
		}
		if res.HighlightedUnread == nil || res.Summary.UnreadCount != 1 {
			t.Fatalf("global summary/highlight must ignore filter: summary=%+v highlight=%+v", res.Summary, res.HighlightedUnread)
		}
	})

	t.Run("manager sees draft_count and drafts in available_years", func(t *testing.T) {
		req := withUser(httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/letters?year=%d&status=read", prevYear), nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		var res ListResult
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Letters) != 1 || res.Letters[0].ID != "l-prev-read" {
			t.Fatalf("unexpected filtered letters: %+v", res.Letters)
		}
		if res.Summary.Year != prevYear || res.Summary.PublishedInYear != 1 {
			t.Fatalf("summary year should reflect filter year: %+v", res.Summary)
		}
		if res.Summary.DraftCount == nil || *res.Summary.DraftCount != 1 {
			t.Fatalf("manager must receive draft_count=1, got %+v", res.Summary.DraftCount)
		}
		if res.HighlightedUnread == nil || res.HighlightedUnread.ID != "l-cur-unread" {
			t.Fatalf("highlighted_unread must be global even when filtered by prevYear/read")
		}
		if len(res.AvailableYears) != 3 {
			t.Fatalf("manager available_years = %+v, want 3 years including draft year", res.AvailableYears)
		}
	})

	t.Run("invalid year or status returns 400", func(t *testing.T) {
		for _, target := range []string{"/api/letters?year=abc", "/api/letters?year=99", "/api/letters?status=unknown"} {
			req := withUser(httptest.NewRequest(http.MethodGet, target, nil), manager)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("GET %s = %d, want 400", target, w.Code)
			}
		}
	})
}

func TestHTTPGetByCompetenceAndReadSemantics(t *testing.T) {
	store := newMemStore()
	pubAt := time.Now().UTC().Add(-time.Hour)
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:               "l-pub",
			Competence:       "2026-12",
			Title:            "Dezembro",
			ExecutiveSummary: "<p>Resumo</p>",
			Status:           StatusPublished,
			AuthorName:       "Gestor",
			PublishedAt:      &pubAt,
		},
		GlobalScenario: "<p>Global</p>",
	}, nil)
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:         "l-draft",
			Competence: "2026-11",
			Title:      "Rascunho",
			Status:     StatusDraft,
			AuthorName: "Gestor",
		},
	}, nil)

	mux := newTestLettersMux(NewHTTPHandler(store, nil))
	owner := auth.User{ID: "u-owner", Name: "Dono", Email: "owner@ex.com", Role: auth.RoleOwner}
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "mgr@ex.com", Role: auth.RoleManager}

	// by-competence: draft retorna null; published retorna resumo sem marcar leitura
	reqDraftComp := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/by-competence/2026-11", nil), manager)
	wDraftComp := httptest.NewRecorder()
	mux.ServeHTTP(wDraftComp, reqDraftComp)
	if wDraftComp.Code != http.StatusOK || !strings.Contains(wDraftComp.Body.String(), `"letter":null`) {
		t.Fatalf("draft by-competence = %d body=%s", wDraftComp.Code, wDraftComp.Body.String())
	}

	reqPubComp := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/by-competence/2026-12", nil), owner)
	wPubComp := httptest.NewRecorder()
	mux.ServeHTTP(wPubComp, reqPubComp)
	if wPubComp.Code != http.StatusOK {
		t.Fatalf("published by-competence = %d body=%s", wPubComp.Code, wPubComp.Body.String())
	}
	var compResp struct {
		Letter *CompetenceLetter `json:"letter"`
	}
	if err := json.Unmarshal(wPubComp.Body.Bytes(), &compResp); err != nil {
		t.Fatal(err)
	}
	if compResp.Letter == nil || compResp.Letter.ID != "l-pub" || compResp.Letter.OwnerReadAt != nil {
		t.Fatalf("unexpected by-competence response: %+v", compResp.Letter)
	}

	// invalid competence returns 400
	reqBadComp := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/by-competence/pdf", nil), owner)
	wBadComp := httptest.NewRecorder()
	mux.ServeHTTP(wBadComp, reqBadComp)
	if wBadComp.Code != http.StatusBadRequest {
		t.Fatalf("invalid competence = %d, want 400", wBadComp.Code)
	}

	// GET /api/letters/{id}: owner recebe 404 em draft
	reqOwnerDraft := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-draft", nil), owner)
	wOwnerDraft := httptest.NewRecorder()
	mux.ServeHTTP(wOwnerDraft, reqOwnerDraft)
	if wOwnerDraft.Code != http.StatusNotFound {
		t.Fatalf("owner GET draft = %d, want 404", wOwnerDraft.Code)
	}

	// manager abre published sem marcar owner_read_at
	reqMgrPub := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-pub", nil), manager)
	wMgrPub := httptest.NewRecorder()
	mux.ServeHTTP(wMgrPub, reqMgrPub)
	if wMgrPub.Code != http.StatusOK {
		t.Fatalf("manager GET published = %d", wMgrPub.Code)
	}
	var mgrResp struct {
		Letter LetterDetail `json:"letter"`
	}
	_ = json.Unmarshal(wMgrPub.Body.Bytes(), &mgrResp)
	if mgrResp.Letter.OwnerReadAt != nil {
		t.Fatalf("manager opening letter must not mark owner_read_at")
	}

	// owner abre published pela 1ª vez -> marca owner_read_at
	reqOwner1 := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-pub", nil), owner)
	wOwner1 := httptest.NewRecorder()
	mux.ServeHTTP(wOwner1, reqOwner1)
	if wOwner1.Code != http.StatusOK {
		t.Fatalf("owner GET published = %d", wOwner1.Code)
	}
	var ownerResp1 struct {
		Letter LetterDetail `json:"letter"`
	}
	_ = json.Unmarshal(wOwner1.Body.Bytes(), &ownerResp1)
	if ownerResp1.Letter.OwnerReadAt == nil {
		t.Fatalf("owner first read must set owner_read_at")
	}

	time.Sleep(10 * time.Millisecond)

	// owner reabre -> preserva timestamp original
	reqOwner2 := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-pub", nil), owner)
	wOwner2 := httptest.NewRecorder()
	mux.ServeHTTP(wOwner2, reqOwner2)
	var ownerResp2 struct {
		Letter LetterDetail `json:"letter"`
	}
	_ = json.Unmarshal(wOwner2.Body.Bytes(), &ownerResp2)
	if !ownerResp2.Letter.OwnerReadAt.Equal(*ownerResp1.Letter.OwnerReadAt) {
		t.Fatalf("owner reopen changed owner_read_at: %v -> %v", ownerResp1.Letter.OwnerReadAt, ownerResp2.Letter.OwnerReadAt)
	}
}

func TestHTTPCreateUpdateDeleteAndConflicts(t *testing.T) {
	store := newMemStore()
	mux := newTestLettersMux(NewHTTPHandler(store, nil))
	manager := auth.User{ID: "u-mgr", Name: "Ana Gestora", Email: "ana@ex.com", Role: auth.RoleManager}
	managerNoName := auth.User{ID: "u-mgr2", Name: "   ", Email: "fallback@ex.com", Role: auth.RoleManager}

	// Create draft deriving author_name from Name
	reqCreate := withUser(httptest.NewRequest(http.MethodPost, "/api/letters", strings.NewReader(`{"competence":"2026-12","title":"Carta Dez","status":"draft"}`)), manager)
	reqCreate.Header.Set("Content-Type", "application/json")
	wCreate := httptest.NewRecorder()
	mux.ServeHTTP(wCreate, reqCreate)
	if wCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/letters = %d body=%s", wCreate.Code, wCreate.Body.String())
	}
	var createResp struct {
		Letter LetterDetail `json:"letter"`
	}
	_ = json.Unmarshal(wCreate.Body.Bytes(), &createResp)
	if createResp.Letter.AuthorName != "Ana Gestora" {
		t.Fatalf("author_name = %q, want Ana Gestora", createResp.Letter.AuthorName)
	}
	id1 := createResp.Letter.ID

	// Create draft with blank Name falls back to Email
	reqCreate2 := withUser(httptest.NewRequest(http.MethodPost, "/api/letters", strings.NewReader(`{"competence":"2026-11","title":"Carta Nov","status":"draft"}`)), managerNoName)
	reqCreate2.Header.Set("Content-Type", "application/json")
	wCreate2 := httptest.NewRecorder()
	mux.ServeHTTP(wCreate2, reqCreate2)
	if wCreate2.Code != http.StatusCreated {
		t.Fatalf("POST /api/letters fallback = %d body=%s", wCreate2.Code, wCreate2.Body.String())
	}
	var createResp2 struct {
		Letter LetterDetail `json:"letter"`
	}
	_ = json.Unmarshal(wCreate2.Body.Bytes(), &createResp2)
	if createResp2.Letter.AuthorName != "fallback@ex.com" {
		t.Fatalf("author_name fallback = %q, want fallback@ex.com", createResp2.Letter.AuthorName)
	}
	id2 := createResp2.Letter.ID

	// Conflict 409 on duplicate competence with existing_id and competence
	reqDup := withUser(httptest.NewRequest(http.MethodPost, "/api/letters", strings.NewReader(`{"competence":"2026-12","title":"Duplicada","status":"draft"}`)), manager)
	reqDup.Header.Set("Content-Type", "application/json")
	wDup := httptest.NewRecorder()
	mux.ServeHTTP(wDup, reqDup)
	if wDup.Code != http.StatusConflict {
		t.Fatalf("duplicate POST = %d, want 409", wDup.Code)
	}
	var conflictBody map[string]string
	_ = json.Unmarshal(wDup.Body.Bytes(), &conflictBody)
	if conflictBody["existing_id"] != id1 || conflictBody["competence"] != "2026-12" {
		t.Fatalf("unexpected conflict body: %+v", conflictBody)
	}

	// PUT conflict when changing competence to existing one
	reqPutConflict := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id2, strings.NewReader(`{"competence":"2026-12","title":"Colisão","status":"draft"}`)), manager)
	reqPutConflict.Header.Set("Content-Type", "application/json")
	wPutConflict := httptest.NewRecorder()
	mux.ServeHTTP(wPutConflict, reqPutConflict)
	if wPutConflict.Code != http.StatusConflict {
		t.Fatalf("PUT competence collision = %d, want 409", wPutConflict.Code)
	}
	var putConflictBody map[string]string
	_ = json.Unmarshal(wPutConflict.Body.Bytes(), &putConflictBody)
	if putConflictBody["existing_id"] != id1 || putConflictBody["competence"] != "2026-12" {
		t.Fatalf("unexpected PUT conflict body: %+v", putConflictBody)
	}

	// PUT draft -> published + competence edit
	reqPub := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id1, strings.NewReader(`{"competence":"2026-10","title":"Carta Out","executive_summary":"<p>Resumo</p>","global_scenario":"<p>Global</p>","status":"published"}`)), manager)
	reqPub.Header.Set("Content-Type", "application/json")
	wPub := httptest.NewRecorder()
	mux.ServeHTTP(wPub, reqPub)
	if wPub.Code != http.StatusOK {
		t.Fatalf("PUT publish = %d body=%s", wPub.Code, wPub.Body.String())
	}

	// PUT published -> draft returns 409
	reqRevert := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id1, strings.NewReader(`{"competence":"2026-10","title":"Carta Out","executive_summary":"<p>Resumo</p>","global_scenario":"<p>Global</p>","status":"draft"}`)), manager)
	reqRevert.Header.Set("Content-Type", "application/json")
	wRevert := httptest.NewRecorder()
	mux.ServeHTTP(wRevert, reqRevert)
	if wRevert.Code != http.StatusConflict {
		t.Fatalf("PUT published->draft = %d, want 409", wRevert.Code)
	}

	// DELETE published returns 409; DELETE draft returns 204
	reqDelPub := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/"+id1, nil), manager)
	wDelPub := httptest.NewRecorder()
	mux.ServeHTTP(wDelPub, reqDelPub)
	if wDelPub.Code != http.StatusConflict {
		t.Fatalf("DELETE published = %d, want 409", wDelPub.Code)
	}

	reqDelDraft := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/"+id2, nil), manager)
	wDelDraft := httptest.NewRecorder()
	mux.ServeHTTP(wDelDraft, reqDelDraft)
	if wDelDraft.Code != http.StatusNoContent {
		t.Fatalf("DELETE draft = %d, want 204", wDelDraft.Code)
	}
}

func TestHTTPPDFEndpoints(t *testing.T) {
	store := newMemStore()
	pubAt := time.Now().UTC()
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:               "l-pub-pdf-only",
			Competence:       "2026-12",
			Title:            "Só PDF",
			ExecutiveSummary: "<p>Resumo</p>",
			Status:           StatusPublished,
			AuthorName:       "Gestor",
			PublishedAt:      &pubAt,
		},
	}, nil)
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{
			ID:         "l-draft",
			Competence: "2026-11",
			Title:      "Rascunho",
			Status:     StatusDraft,
			AuthorName: "Gestor",
		},
	}, nil)

	mux := newTestLettersMux(NewHTTPHandler(store, nil))
	owner := auth.User{ID: "u-owner", Name: "Dono", Email: "o@ex.com", Role: auth.RoleOwner}
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "m@ex.com", Role: auth.RoleManager}

	// PUT valid PDF on published letter
	body, ct := makeMultipartPDF(t, "file", "carta-2026-12.pdf", []byte("%PDF-1.4 payload"))
	reqPut := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-pub-pdf-only/pdf", body), manager)
	reqPut.Header.Set("Content-Type", ct)
	wPut := httptest.NewRecorder()
	mux.ServeHTTP(wPut, reqPut)
	if wPut.Code != http.StatusOK {
		t.Fatalf("PUT pdf = %d body=%s", wPut.Code, wPut.Body.String())
	}

	// GET PDF by owner returns headers application/pdf, attachment, nosniff, no-store
	reqGet := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-pub-pdf-only/pdf", nil), owner)
	wGet := httptest.NewRecorder()
	mux.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusOK {
		t.Fatalf("GET pdf = %d", wGet.Code)
	}
	if wGet.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("Content-Type = %q", wGet.Header().Get("Content-Type"))
	}
	if !strings.Contains(wGet.Header().Get("Content-Disposition"), "attachment") || !strings.Contains(wGet.Header().Get("Content-Disposition"), "carta-2026-12.pdf") {
		t.Fatalf("Content-Disposition = %q", wGet.Header().Get("Content-Disposition"))
	}
	if wGet.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", wGet.Header().Get("X-Content-Type-Options"))
	}
	if wGet.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", wGet.Header().Get("Cache-Control"))
	}
	if wGet.Body.String() != "%PDF-1.4 payload" {
		t.Fatalf("unexpected pdf bytes: %q", wGet.Body.String())
	}

	// PUT PDF on draft -> owner gets 404, manager gets 200
	bodyDraft, ctDraft := makeMultipartPDF(t, "file", "rascunho.pdf", []byte("%PDF-1.4 draft"))
	reqPutDraft := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-draft/pdf", bodyDraft), manager)
	reqPutDraft.Header.Set("Content-Type", ctDraft)
	wPutDraft := httptest.NewRecorder()
	mux.ServeHTTP(wPutDraft, reqPutDraft)
	if wPutDraft.Code != http.StatusOK {
		t.Fatalf("PUT draft pdf = %d", wPutDraft.Code)
	}

	reqOwnerDraftPDF := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-draft/pdf", nil), owner)
	wOwnerDraftPDF := httptest.NewRecorder()
	mux.ServeHTTP(wOwnerDraftPDF, reqOwnerDraftPDF)
	if wOwnerDraftPDF.Code != http.StatusNotFound {
		t.Fatalf("owner GET draft pdf = %d, want 404", wOwnerDraftPDF.Code)
	}

	// Invalid PDF (bad magic bytes) -> 400
	badBody, badCT := makeMultipartPDF(t, "file", "fake.pdf", []byte("not a pdf"))
	reqBad := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-draft/pdf", badBody), manager)
	reqBad.Header.Set("Content-Type", badCT)
	wBad := httptest.NewRecorder()
	mux.ServeHTTP(wBad, reqBad)
	if wBad.Code != http.StatusBadRequest {
		t.Fatalf("PUT bad magic pdf = %d, want 400", wBad.Code)
	}

	// Oversized PDF (> 15 MiB) -> 413
	bigBytes := append([]byte("%PDF-1.4"), bytes.Repeat([]byte("a"), MaxPDFSizeBytes)...)
	bigBody, bigCT := makeMultipartPDF(t, "file", "big.pdf", bigBytes)
	reqBig := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-draft/pdf", bigBody), manager)
	reqBig.Header.Set("Content-Type", bigCT)
	wBig := httptest.NewRecorder()
	mux.ServeHTTP(wBig, reqBig)
	if wBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("PUT >15MiB pdf = %d, want 413", wBig.Code)
	}

	// DELETE PDF from published letter without text sections -> 400
	reqDelPubPDF := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-pub-pdf-only/pdf", nil), manager)
	wDelPubPDF := httptest.NewRecorder()
	mux.ServeHTTP(wDelPubPDF, reqDelPubPDF)
	if wDelPubPDF.Code != http.StatusBadRequest {
		t.Fatalf("DELETE pdf invalidating published = %d, want 400", wDelPubPDF.Code)
	}

	// DELETE PDF from draft -> 204
	reqDelDraftPDF := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-draft/pdf", nil), manager)
	wDelDraftPDF := httptest.NewRecorder()
	mux.ServeHTTP(wDelDraftPDF, reqDelDraftPDF)
	if wDelDraftPDF.Code != http.StatusNoContent {
		t.Fatalf("DELETE draft pdf = %d, want 204", wDelDraftPDF.Code)
	}
}

func TestHTTPExtractPDFEndpoints(t *testing.T) {
	store := newMemStore()
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{ID: "l-with-pdf", Competence: "2026-12", Title: "Com PDF", Status: StatusDraft, AuthorName: "Gestor"},
	}, &LetterPDFData{
		Filename:    "carta.pdf",
		ContentType: PDFContentType,
		SizeBytes:   len("%PDF-1.4 ok"),
		Data:        []byte("%PDF-1.4 ok"),
		UploadedAt:  time.Now().UTC(),
	})
	store.seed(LetterDetail{
		LetterSummary: LetterSummary{ID: "l-no-pdf", Competence: "2026-11", Title: "Sem PDF", Status: StatusDraft, AuthorName: "Gestor"},
	}, nil)

	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "m@ex.com", Role: auth.RoleManager}

	t.Run("extract upload success and no DB mutation", func(t *testing.T) {
		ext := &stubExtractor{
			result: ExtractedLetter{
				Title:            "Título Extraído",
				ExecutiveSummary: "<p>Resumo</p>",
				GlobalScenario:   "<p>Global</p>",
			},
		}
		mux := newTestLettersMux(NewHTTPHandler(store, ext))
		writesBefore := store.writeCalls

		body, ct := makeMultipartPDF(t, "file", "upload.pdf", []byte("%PDF-1.4 content"))
		req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/extract-pdf", body), manager)
		req.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("POST /api/letters/extract-pdf = %d body=%s", w.Code, w.Body.String())
		}
		if store.writeCalls != writesBefore {
			t.Fatalf("extract-pdf must not mutate store")
		}
		var resp struct {
			Extracted ExtractedLetter `json:"extracted"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.Extracted.Title != "Título Extraído" || resp.Extracted.ExecutiveSummary != "<p>Resumo</p>" {
			t.Fatalf("unexpected extracted: %+v", resp.Extracted)
		}
	})

	t.Run("extract by ID 404 when missing letter or missing PDF", func(t *testing.T) {
		ext := &stubExtractor{result: ExtractedLetter{Title: "OK"}}
		mux := newTestLettersMux(NewHTTPHandler(store, ext))

		for _, id := range []string{"missing-id", "l-no-pdf"} {
			req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/"+id+"/extract-pdf", nil), manager)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusNotFound {
				t.Fatalf("POST /api/letters/%s/extract-pdf = %d, want 404", id, w.Code)
			}
		}
		if ext.calls != 0 {
			t.Fatalf("extractor should not be called on 404, calls=%d", ext.calls)
		}
	})

	t.Run("extract by ID maps 200, 503, 422, 502 without DB mutation", func(t *testing.T) {
		cases := []struct {
			name     string
			err      error
			wantCode int
		}{
			{name: "ok", err: nil, wantCode: http.StatusOK},
			{name: "missing config 503", err: ErrMissingConfig, wantCode: http.StatusServiceUnavailable},
			{name: "unreadable 422", err: ErrUnreadablePDF, wantCode: http.StatusUnprocessableEntity},
			{name: "upstream 502", err: fmt.Errorf("%w: timeout", ErrUpstream), wantCode: http.StatusBadGateway},
			{name: "unknown error 502", err: errors.New("boom"), wantCode: http.StatusBadGateway},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				ext := &stubExtractor{result: ExtractedLetter{Title: "Carta"}, err: tc.err}
				mux := newTestLettersMux(NewHTTPHandler(store, ext))
				writesBefore := store.writeCalls

				req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/l-with-pdf/extract-pdf", nil), manager)
				w := httptest.NewRecorder()
				mux.ServeHTTP(w, req)

				if w.Code != tc.wantCode {
					b, _ := io.ReadAll(w.Body)
					t.Fatalf("status = %d, want %d (body=%s)", w.Code, tc.wantCode, string(b))
				}
				if tc.wantCode == http.StatusBadGateway {
					var body map[string]string
					if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
						t.Fatalf("decode 502 body: %v", err)
					}
					if body["error"] != ErrUpstream.Error() {
						t.Fatalf("502 error = %q, want generic %q", body["error"], ErrUpstream.Error())
					}
				}
				if store.writeCalls != writesBefore {
					t.Fatalf("extract-pdf must not mutate store")
				}
			})
		}
	})

	t.Run("nil extractor returns 503", func(t *testing.T) {
		mux := newTestLettersMux(NewHTTPHandler(store, nil))
		req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/l-with-pdf/extract-pdf", nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("nil extractor = %d, want 503", w.Code)
		}
	})
}
