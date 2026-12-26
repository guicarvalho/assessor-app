package letters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
	pdf    *LetterPDFMeta
}

type memStore struct {
	letters        map[string]*memLetter
	nextID         int
	writeCalls     int
	upsertPDFErr   error
	deletePDFErr   error
	deleteErr      error
}

func newMemStore() *memStore {
	return &memStore{letters: map[string]*memLetter{}}
}

func (m *memStore) seed(d LetterDetail, pdf *LetterPDFMeta) LetterDetail {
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

func (m *memStore) Delete(_ context.Context, id string) (string, error) {
	m.writeCalls++
	if m.deleteErr != nil {
		return "", m.deleteErr
	}
	entry, ok := m.letters[id]
	if !ok {
		return "", ErrNotFound
	}
	if entry.detail.Status == StatusPublished {
		return "", ErrImmutable
	}
	var objectKey string
	if entry.pdf != nil {
		objectKey = entry.pdf.ObjectKey
	}
	delete(m.letters, id)
	return objectKey, nil
}

func (m *memStore) UpsertPDFMeta(_ context.Context, letterID, filename, objectKey string, sizeBytes int) (LetterPDF, string, error) {
	m.writeCalls++
	if m.upsertPDFErr != nil {
		return LetterPDF{}, "", m.upsertPDFErr
	}
	entry, ok := m.letters[letterID]
	if !ok {
		return LetterPDF{}, "", ErrNotFound
	}
	var oldKey string
	if entry.pdf != nil {
		oldKey = entry.pdf.ObjectKey
	}
	now := time.Now().UTC()
	entry.pdf = &LetterPDFMeta{
		Filename:    filename,
		ContentType: PDFContentType,
		SizeBytes:   sizeBytes,
		ObjectKey:   objectKey,
		UploadedAt:  now,
	}
	fn := filename
	entry.detail.HasPDF = true
	entry.detail.PDFFilename = &fn
	entry.detail.PDFSizeBytes = sizeBytes
	entry.detail.PDF = &LetterPDF{Filename: filename, SizeBytes: sizeBytes, UploadedAt: now}
	return *entry.detail.PDF, oldKey, nil
}

func (m *memStore) GetPDFMeta(_ context.Context, letterID string, includeDrafts bool) (LetterPDFMeta, error) {
	entry, ok := m.letters[letterID]
	if !ok || entry.pdf == nil {
		return LetterPDFMeta{}, ErrNotFound
	}
	if !includeDrafts && entry.detail.Status == StatusDraft {
		return LetterPDFMeta{}, ErrNotFound
	}
	return *entry.pdf, nil
}

func (m *memStore) DeletePDFMeta(_ context.Context, letterID string) (string, error) {
	m.writeCalls++
	if m.deletePDFErr != nil {
		return "", m.deletePDFErr
	}
	entry, ok := m.letters[letterID]
	if !ok {
		return "", ErrNotFound
	}
	if entry.detail.Status == StatusPublished && !HasAnyTextSection(entry.detail.GlobalScenario, entry.detail.NationalScenario, entry.detail.PortfolioStrategy) {
		return "", fmt.Errorf("%w: carta publicada sem seções de texto não pode ficar sem PDF", ErrInvalidInput)
	}
	var oldKey string
	if entry.pdf != nil {
		oldKey = entry.pdf.ObjectKey
	}
	entry.pdf = nil
	entry.detail.HasPDF = false
	entry.detail.PDFFilename = nil
	entry.detail.PDFSizeBytes = 0
	entry.detail.PDF = nil
	return oldKey, nil
}

type fakeObjectStore struct {
	objects      map[string][]byte
	putCalls     []string
	getCalls     []string
	deleteCalls  []string
	presignCalls int
	lastTTL      time.Duration
	putErr       error
	getErr       error
	deleteErr    error
	presignErr   error
}

func newFakeObjectStore() *fakeObjectStore {
	return &fakeObjectStore{objects: map[string][]byte{}}
}

func (f *fakeObjectStore) Put(_ context.Context, key string, data []byte) error {
	f.putCalls = append(f.putCalls, key)
	if f.putErr != nil {
		return f.putErr
	}
	f.objects[key] = append([]byte(nil), data...)
	return nil
}

func (f *fakeObjectStore) Get(_ context.Context, key string) ([]byte, error) {
	f.getCalls = append(f.getCalls, key)
	if f.getErr != nil {
		return nil, f.getErr
	}
	data, ok := f.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	return append([]byte(nil), data...), nil
}

func (f *fakeObjectStore) Delete(_ context.Context, key string) error {
	f.deleteCalls = append(f.deleteCalls, key)
	if f.deleteErr != nil {
		return f.deleteErr
	}
	delete(f.objects, key)
	return nil
}

func (f *fakeObjectStore) PresignGet(_ context.Context, key, filename string, ttl time.Duration) (string, error) {
	f.presignCalls++
	f.lastTTL = ttl
	if f.presignErr != nil {
		return "", f.presignErr
	}
	return fmt.Sprintf("http://127.0.0.1:9000/assessor-letters/%s?filename=%s&ttl=%d", key, filename, int(ttl.Seconds())), nil
}

type stubExtractor struct {
	result   ExtractedLetter
	err      error
	calls    int
	lastData []byte
}

func (s *stubExtractor) Extract(_ context.Context, _ string, data []byte) (ExtractedLetter, error) {
	s.calls++
	s.lastData = append([]byte(nil), data...)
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

func captureLogs(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(orig)
	fn()
	return buf.String()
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

	mux := newTestLettersMux(NewHTTPHandler(store, newFakeObjectStore(), nil))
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

	mux := newTestLettersMux(NewHTTPHandler(store, newFakeObjectStore(), nil))
	owner := auth.User{ID: "u-owner", Name: "Dono", Email: "owner@ex.com", Role: auth.RoleOwner}
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "mgr@ex.com", Role: auth.RoleManager}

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

	reqBadComp := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/by-competence/pdf", nil), owner)
	wBadComp := httptest.NewRecorder()
	mux.ServeHTTP(wBadComp, reqBadComp)
	if wBadComp.Code != http.StatusBadRequest {
		t.Fatalf("invalid competence = %d, want 400", wBadComp.Code)
	}

	reqOwnerDraft := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-draft", nil), owner)
	wOwnerDraft := httptest.NewRecorder()
	mux.ServeHTTP(wOwnerDraft, reqOwnerDraft)
	if wOwnerDraft.Code != http.StatusNotFound {
		t.Fatalf("owner GET draft = %d, want 404", wOwnerDraft.Code)
	}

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
	obj := newFakeObjectStore()
	mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))
	manager := auth.User{ID: "u-mgr", Name: "Ana Gestora", Email: "ana@ex.com", Role: auth.RoleManager}
	managerNoName := auth.User{ID: "u-mgr2", Name: "   ", Email: "fallback@ex.com", Role: auth.RoleManager}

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

	reqPutConflict := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id2, strings.NewReader(`{"competence":"2026-12","title":"Colisão","status":"draft"}`)), manager)
	reqPutConflict.Header.Set("Content-Type", "application/json")
	wPutConflict := httptest.NewRecorder()
	mux.ServeHTTP(wPutConflict, reqPutConflict)
	if wPutConflict.Code != http.StatusConflict {
		t.Fatalf("PUT competence collision = %d, want 409", wPutConflict.Code)
	}

	reqPub := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id1, strings.NewReader(`{"competence":"2026-10","title":"Carta Out","executive_summary":"<p>Resumo</p>","global_scenario":"<p>Global</p>","status":"published"}`)), manager)
	reqPub.Header.Set("Content-Type", "application/json")
	wPub := httptest.NewRecorder()
	mux.ServeHTTP(wPub, reqPub)
	if wPub.Code != http.StatusOK {
		t.Fatalf("PUT publish = %d body=%s", wPub.Code, wPub.Body.String())
	}

	reqRevert := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/"+id1, strings.NewReader(`{"competence":"2026-10","title":"Carta Out","executive_summary":"<p>Resumo</p>","global_scenario":"<p>Global</p>","status":"draft"}`)), manager)
	reqRevert.Header.Set("Content-Type", "application/json")
	wRevert := httptest.NewRecorder()
	mux.ServeHTTP(wRevert, reqRevert)
	if wRevert.Code != http.StatusConflict {
		t.Fatalf("PUT published->draft = %d, want 409", wRevert.Code)
	}

	reqDelPub := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/"+id1, nil), manager)
	wDelPub := httptest.NewRecorder()
	mux.ServeHTTP(wDelPub, reqDelPub)
	if wDelPub.Code != http.StatusConflict {
		t.Fatalf("DELETE published = %d, want 409", wDelPub.Code)
	}

	// DELETE draft without PDF returns 204 and never calls ObjectStore.Delete("")
	reqDelDraft := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/"+id2, nil), manager)
	wDelDraft := httptest.NewRecorder()
	mux.ServeHTTP(wDelDraft, reqDelDraft)
	if wDelDraft.Code != http.StatusNoContent {
		t.Fatalf("DELETE draft = %d, want 204", wDelDraft.Code)
	}
	if len(obj.deleteCalls) != 0 {
		t.Fatalf("DELETE draft without PDF must not call ObjectStore.Delete, got %v", obj.deleteCalls)
	}
}

func TestHTTPPDFEndpoints(t *testing.T) {
	store := newMemStore()
	obj := newFakeObjectStore()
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

	mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))
	owner := auth.User{ID: "u-owner", Name: "Dono", Email: "o@ex.com", Role: auth.RoleOwner}
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "m@ex.com", Role: auth.RoleManager}

	// PUT PDF on non-existent letter checks existence BEFORE calling ObjectStore.Put (no orphan upload)
	missingBody, missingCT := makeMultipartPDF(t, "file", "ghost.pdf", []byte("%PDF-1.4 ghost"))
	reqMissing := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/missing-id/pdf", missingBody), manager)
	reqMissing.Header.Set("Content-Type", missingCT)
	wMissing := httptest.NewRecorder()
	mux.ServeHTTP(wMissing, reqMissing)
	if wMissing.Code != http.StatusNotFound {
		t.Fatalf("PUT pdf missing letter = %d, want 404", wMissing.Code)
	}
	if len(obj.putCalls) != 0 {
		t.Fatalf("PUT pdf missing letter must not call ObjectStore.Put, got %v", obj.putCalls)
	}

	// PUT valid PDF on published letter stores object and metadata
	body, ct := makeMultipartPDF(t, "file", "carta-2026-12.pdf", []byte("%PDF-1.4 payload"))
	reqPut := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-pub-pdf-only/pdf", body), manager)
	reqPut.Header.Set("Content-Type", ct)
	wPut := httptest.NewRecorder()
	mux.ServeHTTP(wPut, reqPut)
	if wPut.Code != http.StatusOK {
		t.Fatalf("PUT pdf = %d body=%s", wPut.Code, wPut.Body.String())
	}
	if len(obj.putCalls) != 1 || len(obj.deleteCalls) != 0 {
		t.Fatalf("expected 1 put and 0 deletes, got puts=%v deletes=%v", obj.putCalls, obj.deleteCalls)
	}
	firstKey := obj.putCalls[0]
	if string(obj.objects[firstKey]) != "%PDF-1.4 payload" {
		t.Fatalf("unexpected object payload: %q", string(obj.objects[firstKey]))
	}

	// Replace PDF on published letter deletes previous object key
	body2, ct2 := makeMultipartPDF(t, "file", "carta-2026-12-v2.pdf", []byte("%PDF-1.4 payload v2"))
	reqPut2 := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-pub-pdf-only/pdf", body2), manager)
	reqPut2.Header.Set("Content-Type", ct2)
	wPut2 := httptest.NewRecorder()
	mux.ServeHTTP(wPut2, reqPut2)
	if wPut2.Code != http.StatusOK {
		t.Fatalf("PUT pdf replace = %d body=%s", wPut2.Code, wPut2.Body.String())
	}
	if len(obj.deleteCalls) != 1 || obj.deleteCalls[0] != firstKey {
		t.Fatalf("expected delete of old key %q, got %v", firstKey, obj.deleteCalls)
	}

	// GET PDF by owner returns 302 Found with Location and Cache-Control: no-store
	reqGet := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-pub-pdf-only/pdf", nil), owner)
	wGet := httptest.NewRecorder()
	mux.ServeHTTP(wGet, reqGet)
	if wGet.Code != http.StatusFound {
		t.Fatalf("GET pdf = %d, want 302", wGet.Code)
	}
	if wGet.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", wGet.Header().Get("Cache-Control"))
	}
	if !strings.Contains(wGet.Header().Get("Location"), "carta-2026-12-v2.pdf") || !strings.Contains(wGet.Header().Get("Location"), "ttl=300") {
		t.Fatalf("Location = %q, want presigned URL with filename and ttl=300", wGet.Header().Get("Location"))
	}

	// PUT PDF on draft -> manager gets 302, owner gets 404 WITHOUT calling PresignGet
	bodyDraft, ctDraft := makeMultipartPDF(t, "file", "rascunho.pdf", []byte("%PDF-1.4 draft"))
	reqPutDraft := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-draft/pdf", bodyDraft), manager)
	reqPutDraft.Header.Set("Content-Type", ctDraft)
	wPutDraft := httptest.NewRecorder()
	mux.ServeHTTP(wPutDraft, reqPutDraft)
	if wPutDraft.Code != http.StatusOK {
		t.Fatalf("PUT draft pdf = %d", wPutDraft.Code)
	}
	draftKey := store.letters["l-draft"].pdf.ObjectKey

	presignBefore := obj.presignCalls
	reqOwnerDraftPDF := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-draft/pdf", nil), owner)
	wOwnerDraftPDF := httptest.NewRecorder()
	mux.ServeHTTP(wOwnerDraftPDF, reqOwnerDraftPDF)
	if wOwnerDraftPDF.Code != http.StatusNotFound {
		t.Fatalf("owner GET draft pdf = %d, want 404", wOwnerDraftPDF.Code)
	}
	if obj.presignCalls != presignBefore {
		t.Fatalf("owner GET draft pdf must not call PresignGet")
	}

	reqMgrDraftPDF := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-draft/pdf", nil), manager)
	wMgrDraftPDF := httptest.NewRecorder()
	mux.ServeHTTP(wMgrDraftPDF, reqMgrDraftPDF)
	if wMgrDraftPDF.Code != http.StatusFound {
		t.Fatalf("manager GET draft pdf = %d, want 302", wMgrDraftPDF.Code)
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

	// DELETE PDF from draft -> 204 and deletes objectKey
	obj.deleteCalls = nil
	reqDelDraftPDF := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-draft/pdf", nil), manager)
	wDelDraftPDF := httptest.NewRecorder()
	mux.ServeHTTP(wDelDraftPDF, reqDelDraftPDF)
	if wDelDraftPDF.Code != http.StatusNoContent {
		t.Fatalf("DELETE draft pdf = %d, want 204", wDelDraftPDF.Code)
	}
	if len(obj.deleteCalls) != 1 || obj.deleteCalls[0] != draftKey {
		t.Fatalf("DELETE draft pdf deleteCalls = %v, want [%s]", obj.deleteCalls, draftKey)
	}

	// Idempotent DELETE PDF when letter has no PDF -> 204 and never calls ObjectStore.Delete("")
	obj.deleteCalls = nil
	reqDelEmpty := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-draft/pdf", nil), manager)
	wDelEmpty := httptest.NewRecorder()
	mux.ServeHTTP(wDelEmpty, reqDelEmpty)
	if wDelEmpty.Code != http.StatusNoContent {
		t.Fatalf("idempotent DELETE pdf = %d, want 204", wDelEmpty.Code)
	}
	if len(obj.deleteCalls) != 0 {
		t.Fatalf("idempotent DELETE pdf must not call ObjectStore.Delete, got %v", obj.deleteCalls)
	}
}

func TestHTTPObjectStorageFailuresAndBestEffortCleanup(t *testing.T) {
	manager := auth.User{ID: "u-mgr", Name: "Gestor", Email: "m@ex.com", Role: auth.RoleManager}

	t.Run("PutPDF returns 502 without mutating DB when ObjectStore.Put fails", func(t *testing.T) {
		store := newMemStore()
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-1", Competence: "2026-12", Title: "Carta", Status: StatusDraft, AuthorName: "Gestor"},
		}, nil)
		obj := newFakeObjectStore()
		obj.putErr = errors.New("s3 down")
		mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))

		body, ct := makeMultipartPDF(t, "file", "a.pdf", []byte("%PDF-1.4 ok"))
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-1/pdf", body), manager)
		req.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		var resp map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["error"] != ErrObjectStorageUnavailable.Error() {
			t.Fatalf("error = %q, want %q", resp["error"], ErrObjectStorageUnavailable.Error())
		}
		if store.letters["l-1"].pdf != nil {
			t.Fatalf("DB metadata must not be written when S3 Put fails")
		}
	})

	t.Run("PutPDF cleans up new object in best-effort when DB upsert fails", func(t *testing.T) {
		store := newMemStore()
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-1", Competence: "2026-12", Title: "Carta", Status: StatusDraft, AuthorName: "Gestor"},
		}, nil)
		store.upsertPDFErr = errors.New("db down")
		obj := newFakeObjectStore()
		mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))

		body, ct := makeMultipartPDF(t, "file", "a.pdf", []byte("%PDF-1.4 ok"))
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-1/pdf", body), manager)
		req.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", w.Code)
		}
		if len(obj.putCalls) != 1 || len(obj.deleteCalls) != 1 || obj.deleteCalls[0] != obj.putCalls[0] {
			t.Fatalf("expected rollback delete of %v, got deletes=%v", obj.putCalls, obj.deleteCalls)
		}
	})

	t.Run("PutPDF replacement logs error on old object cleanup failure and still returns 200", func(t *testing.T) {
		store := newMemStore()
		obj := newFakeObjectStore()
		obj.objects["letters/l-1/old.pdf"] = []byte("%PDF-1.4 old")
		obj.deleteErr = errors.New("delete boom")
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-1", Competence: "2026-12", Title: "Carta", Status: StatusDraft, AuthorName: "Gestor"},
		}, &LetterPDFMeta{
			Filename:    "old.pdf",
			ContentType: PDFContentType,
			SizeBytes:   12,
			ObjectKey:   "letters/l-1/old.pdf",
			UploadedAt:  time.Now().UTC(),
		})
		mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))

		body, ct := makeMultipartPDF(t, "file", "new.pdf", []byte("%PDF-1.4 new"))
		req := withUser(httptest.NewRequest(http.MethodPut, "/api/letters/l-1/pdf", body), manager)
		req.Header.Set("Content-Type", ct)
		w := httptest.NewRecorder()
		logs := captureLogs(t, func() {
			mux.ServeHTTP(w, req)
		})

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", w.Code)
		}
		if !strings.Contains(logs, "delete boom") || !strings.Contains(logs, "letters/l-1/old.pdf") {
			t.Fatalf("expected cleanup error log, got: %q", logs)
		}
	})

	t.Run("GetPDF returns 502 when PresignGet fails", func(t *testing.T) {
		store := newMemStore()
		obj := newFakeObjectStore()
		obj.presignErr = errors.New("presign boom")
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-1", Competence: "2026-12", Title: "Carta", Status: StatusDraft, AuthorName: "Gestor"},
		}, &LetterPDFMeta{Filename: "a.pdf", ContentType: PDFContentType, SizeBytes: 10, ObjectKey: "letters/l-1/a.pdf"})
		mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))

		req := withUser(httptest.NewRequest(http.MethodGet, "/api/letters/l-1/pdf", nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		var resp map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["error"] != ErrObjectStorageUnavailable.Error() {
			t.Fatalf("error = %q, want %q", resp["error"], ErrObjectStorageUnavailable.Error())
		}
	})

	t.Run("DeletePDF and Delete draft log best-effort cleanup error and still return 204", func(t *testing.T) {
		store := newMemStore()
		obj := newFakeObjectStore()
		obj.deleteErr = errors.New("cleanup failed")
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-1", Competence: "2026-12", Title: "Carta", Status: StatusDraft, AuthorName: "Gestor"},
		}, &LetterPDFMeta{Filename: "a.pdf", ContentType: PDFContentType, SizeBytes: 10, ObjectKey: "letters/l-1/k1.pdf"})
		store.seed(LetterDetail{
			LetterSummary: LetterSummary{ID: "l-2", Competence: "2026-11", Title: "Carta 2", Status: StatusDraft, AuthorName: "Gestor"},
		}, &LetterPDFMeta{Filename: "b.pdf", ContentType: PDFContentType, SizeBytes: 10, ObjectKey: "letters/l-2/k2.pdf"})
		mux := newTestLettersMux(NewHTTPHandler(store, obj, nil))

		w1 := httptest.NewRecorder()
		logs1 := captureLogs(t, func() {
			req := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-1/pdf", nil), manager)
			mux.ServeHTTP(w1, req)
		})
		if w1.Code != http.StatusNoContent || !strings.Contains(logs1, "letters/l-1/k1.pdf") {
			t.Fatalf("DeletePDF = %d logs=%q", w1.Code, logs1)
		}

		w2 := httptest.NewRecorder()
		logs2 := captureLogs(t, func() {
			req := withUser(httptest.NewRequest(http.MethodDelete, "/api/letters/l-2", nil), manager)
			mux.ServeHTTP(w2, req)
		})
		if w2.Code != http.StatusNoContent || !strings.Contains(logs2, "letters/l-2/k2.pdf") {
			t.Fatalf("Delete draft = %d logs=%q", w2.Code, logs2)
		}
	})
}

func TestHTTPExtractPDFEndpoints(t *testing.T) {
	store := newMemStore()
	obj := newFakeObjectStore()
	pdfBytes := []byte("%PDF-1.4 ok")
	obj.objects["letters/l-with-pdf/obj.pdf"] = pdfBytes

	store.seed(LetterDetail{
		LetterSummary: LetterSummary{ID: "l-with-pdf", Competence: "2026-12", Title: "Com PDF", Status: StatusDraft, AuthorName: "Gestor"},
	}, &LetterPDFMeta{
		Filename:    "carta.pdf",
		ContentType: PDFContentType,
		SizeBytes:   len(pdfBytes),
		ObjectKey:   "letters/l-with-pdf/obj.pdf",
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
		mux := newTestLettersMux(NewHTTPHandler(store, obj, ext))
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

	t.Run("extract by ID reads bytes from ObjectStore", func(t *testing.T) {
		ext := &stubExtractor{result: ExtractedLetter{Title: "OK"}}
		mux := newTestLettersMux(NewHTTPHandler(store, obj, ext))

		req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/l-with-pdf/extract-pdf", nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s", w.Code, w.Body.String())
		}
		if !bytes.Equal(ext.lastData, pdfBytes) {
			t.Fatalf("extractor data = %q, want %q", string(ext.lastData), string(pdfBytes))
		}
	})

	t.Run("extract by ID 404 when missing letter or missing PDF", func(t *testing.T) {
		ext := &stubExtractor{result: ExtractedLetter{Title: "OK"}}
		mux := newTestLettersMux(NewHTTPHandler(store, obj, ext))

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

	t.Run("extract by ID returns 502 when ObjectStore.Get fails", func(t *testing.T) {
		failObj := newFakeObjectStore()
		failObj.getErr = errors.New("s3 get failed")
		ext := &stubExtractor{result: ExtractedLetter{Title: "OK"}}
		mux := newTestLettersMux(NewHTTPHandler(store, failObj, ext))

		req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/l-with-pdf/extract-pdf", nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", w.Code)
		}
		var resp map[string]string
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["error"] != ErrObjectStorageUnavailable.Error() {
			t.Fatalf("error = %q, want %q", resp["error"], ErrObjectStorageUnavailable.Error())
		}
		if ext.calls != 0 {
			t.Fatalf("extractor must not be called when ObjectStore.Get fails")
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
				mux := newTestLettersMux(NewHTTPHandler(store, obj, ext))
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

	t.Run("nil extractor returns 503 BEFORE calling ObjectStore.Get", func(t *testing.T) {
		spyObj := newFakeObjectStore()
		mux := newTestLettersMux(NewHTTPHandler(store, spyObj, nil))
		req := withUser(httptest.NewRequest(http.MethodPost, "/api/letters/l-with-pdf/extract-pdf", nil), manager)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("nil extractor = %d, want 503", w.Code)
		}
		if len(spyObj.getCalls) != 0 {
			t.Fatalf("nil extractor must not call ObjectStore.Get, got %v", spyObj.getCalls)
		}
	})
}
