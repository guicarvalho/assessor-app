package recommendations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"assessor/internal/auth"
)

type fakeStore struct {
	recs      []Recommendation
	lastQuery string
	lastUser  string
	lastName  string
	err       error
}

func (f *fakeStore) List(_ context.Context, status string) ([]Recommendation, error) {
	f.lastQuery = status
	if f.err != nil {
		return nil, f.err
	}
	out := []Recommendation{}
	for _, r := range f.recs {
		if status == "" || r.Status == status {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeStore) Create(_ context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error) {
	if f.err != nil {
		return Recommendation{}, f.err
	}
	valid, err := ValidateCreateInput(in)
	if err != nil {
		return Recommendation{}, err
	}
	f.lastUser = createdByUserID
	f.lastName = createdByName
	now := time.Date(2026, 12, 19, 16, 30, 0, 0, time.UTC)
	items := make([]Item, 0, len(valid.Items))
	for _, it := range valid.Items {
		items = append(items, Item{
			ID:         "item-1",
			Operation:  it.Operation,
			AssetClass: it.AssetClass,
			Asset:      it.Asset,
			TargetType: it.TargetType,
			AmountBRL:  it.AmountBRL,
		})
	}
	rec := Recommendation{
		ID:              "rec-1",
		RecommendedDate: valid.RecommendedDate,
		Notes:           valid.Notes,
		Status:          StatusPending,
		CreatedByName:   createdByName,
		CreatedAt:       now,
		UpdatedAt:       now,
		Items:           items,
	}
	f.recs = append([]Recommendation{rec}, f.recs...)
	return rec, nil
}

func (f *fakeStore) UpdateStatus(_ context.Context, id, status string) (Recommendation, error) {
	if f.err != nil {
		return Recommendation{}, f.err
	}
	if id == "" || !IsValidStatus(status) {
		return Recommendation{}, ErrInvalidInput
	}
	for i := range f.recs {
		if f.recs[i].ID == id {
			f.recs[i].Status = status
			f.recs[i].UpdatedAt = f.recs[i].UpdatedAt.Add(time.Minute)
			return f.recs[i], nil
		}
	}
	return Recommendation{}, ErrNotFound
}

func (f *fakeStore) Delete(_ context.Context, id string) error {
	if f.err != nil {
		return f.err
	}
	if id == "" {
		return ErrInvalidInput
	}
	for i := range f.recs {
		if f.recs[i].ID == id {
			f.recs = append(f.recs[:i], f.recs[i+1:]...)
			return nil
		}
	}
	return ErrNotFound
}

func withAuthUser(r *http.Request) *http.Request {
	return r.WithContext(auth.WithUser(r.Context(), auth.User{
		ID:   "user-123",
		Name: "Gestor",
		Role: auth.RoleManager,
	}))
}

func newTestHTTPMux(s Store) *http.ServeMux {
	h := NewHTTPHandler(s)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/recommendations", h.List)
	mux.HandleFunc("POST /api/recommendations", h.Create)
	mux.HandleFunc("PATCH /api/recommendations/{id}", h.UpdateStatus)
	mux.HandleFunc("DELETE /api/recommendations/{id}", h.Delete)
	return mux
}

func TestHTTPList(t *testing.T) {
	fs := &fakeStore{recs: []Recommendation{
		{ID: "r1", Status: StatusPending, Items: []Item{}},
		{ID: "r2", Status: StatusExecuted, Items: []Item{}},
	}}
	mux := newTestHTTPMux(fs)

	req := withAuthUser(httptest.NewRequest(http.MethodGet, "/api/recommendations", nil))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing Cache-Control: no-store")
	}
	var resp struct {
		Recommendations []Recommendation `json:"recommendations"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Recommendations) != 2 {
		t.Fatalf("len = %d, want 2", len(resp.Recommendations))
	}

	req = withAuthUser(httptest.NewRequest(http.MethodGet, "/api/recommendations?status=executed", nil))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK || fs.lastQuery != StatusExecuted {
		t.Fatalf("status=%d lastQuery=%q", w.Code, fs.lastQuery)
	}
	resp.Recommendations = nil
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode filtered: %v", err)
	}
	if len(resp.Recommendations) != 1 || resp.Recommendations[0].ID != "r2" {
		t.Fatalf("filtered = %+v", resp.Recommendations)
	}

	req = withAuthUser(httptest.NewRequest(http.MethodGet, "/api/recommendations?status=invalid", nil))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid status = %d, want 400", w.Code)
	}
}

func TestHTTPCreate(t *testing.T) {
	fs := &fakeStore{}
	mux := newTestHTTPMux(fs)

	validBody := `{
		"recommended_date": "2026-12-19",
		"notes": "Troca de FII",
		"items": [
			{"operation": "sell", "asset_class": "FIIs", "asset": "XPLG11", "target_type": "total", "amount_brl": null},
			{"operation": "buy", "asset_class": "FIIs", "asset": "IMBB11", "target_type": "amount", "amount_brl": "18500.00"}
		]
	}`

	req := withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(validBody)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 body=%s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing Cache-Control: no-store")
	}
	if fs.lastUser != "user-123" || fs.lastName != "Gestor" {
		t.Fatalf("author not taken from context: id=%q name=%q", fs.lastUser, fs.lastName)
	}
	var resp struct {
		Recommendation Recommendation `json:"recommendation"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Recommendation.Status != StatusPending || len(resp.Recommendation.Items) != 2 {
		t.Fatalf("unexpected rec: %+v", resp.Recommendation)
	}

	// Missing auth context
	req = httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(validBody))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("no auth context = %d, want 401", w.Code)
	}

	// Wrong content-type -> 415
	req = withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(validBody)))
	req.Header.Set("Content-Type", "text/plain")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("wrong content-type = %d, want 415", w.Code)
	}

	// Body > 64 KiB -> 413
	huge := `{"notes":"` + strings.Repeat("a", maxBodyBytes+10) + `"}`
	req = withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(huge)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body = %d, want 413", w.Code)
	}

	// Invalid payload -> 400
	bad := `{"recommended_date":"2026-12-19","items":[{"operation":"buy","asset_class":"FIIs","asset":"IMBB11","target_type":"total"}]}`
	req = withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(bad)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid payload = %d, want 400", w.Code)
	}

	// Trailing JSON token -> 400
	trailing := validBody + ` {"extra":true}`
	req = withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(trailing)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("trailing token = %d, want 400", w.Code)
	}

	// Oversized amount exceeding numeric(18,2) -> 400
	overflow := `{"recommended_date":"2026-12-19","items":[{"operation":"buy","asset_class":"FIIs","asset":"IMBB11","target_type":"amount","amount_brl":"10000000000000000.00"}]}`
	req = withAuthUser(httptest.NewRequest(http.MethodPost, "/api/recommendations", strings.NewReader(overflow)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("oversized amount = %d, want 400", w.Code)
	}
}

func TestHTTPUpdateStatusAndDelete(t *testing.T) {
	fs := &fakeStore{recs: []Recommendation{
		{ID: "rec-1", Status: StatusPending, Items: []Item{}},
	}}
	mux := newTestHTTPMux(fs)

	// Wrong content-type on PATCH -> 415
	req := withAuthUser(httptest.NewRequest(http.MethodPatch, "/api/recommendations/rec-1", strings.NewReader(`{"status":"executed"}`)))
	req.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("PATCH wrong ct = %d, want 415", w.Code)
	}

	// Oversized body on PATCH -> 413
	huge := `{"status":"` + strings.Repeat("x", maxBodyBytes+10) + `"}`
	req = withAuthUser(httptest.NewRequest(http.MethodPatch, "/api/recommendations/rec-1", strings.NewReader(huge)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("PATCH oversized = %d, want 413", w.Code)
	}

	// Invalid status on PATCH -> 400
	req = withAuthUser(httptest.NewRequest(http.MethodPatch, "/api/recommendations/rec-1", strings.NewReader(`{"status":"bogus"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("PATCH invalid status = %d, want 400", w.Code)
	}

	// Valid PATCH -> 200
	req = withAuthUser(httptest.NewRequest(http.MethodPatch, "/api/recommendations/rec-1", strings.NewReader(`{"status":"executed"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH valid = %d, want 200 body=%s", w.Code, w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("PATCH missing Cache-Control: no-store")
	}
	var resp struct {
		Recommendation Recommendation `json:"recommendation"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode PATCH: %v", err)
	}
	if resp.Recommendation.Status != StatusExecuted {
		t.Fatalf("PATCH status = %q, want %q", resp.Recommendation.Status, StatusExecuted)
	}

	// PATCH missing -> 404
	req = withAuthUser(httptest.NewRequest(http.MethodPatch, "/api/recommendations/missing", strings.NewReader(`{"status":"discarded"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("PATCH missing = %d, want 404", w.Code)
	}

	// DELETE valid -> 204
	req = withAuthUser(httptest.NewRequest(http.MethodDelete, "/api/recommendations/rec-1", nil))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("DELETE valid = %d, want 204", w.Code)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("DELETE missing Cache-Control: no-store")
	}
	if w.Body.Len() != 0 {
		t.Fatalf("DELETE expected empty body, got %q", w.Body.String())
	}

	// DELETE missing -> 404
	req = withAuthUser(httptest.NewRequest(http.MethodDelete, "/api/recommendations/rec-1", nil))
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing = %d, want 404", w.Code)
	}
}
