package letters

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"assessor/internal/auth"
)

const (
	maxJSONBodyBytes      = 1 << 20                 // 1 MiB para HTML rico
	maxMultipartBodyBytes = MaxPDFSizeBytes + 1<<20 // 15 MiB + overhead de multipart
)

// HTTPHandler expõe os endpoints REST de /api/letters.
type HTTPHandler struct {
	store      Store
	objects    ObjectStore
	extractor  Extractor
	presignTTL time.Duration
}

// NewHTTPHandler cria o handler HTTP de cartas mensais.
func NewHTTPHandler(store Store, objects ObjectStore, extractor Extractor) *HTTPHandler {
	return &HTTPHandler{
		store:      store,
		objects:    objects,
		extractor:  extractor,
		presignTTL: DefaultPresignTTL,
	}
}

func (h *HTTPHandler) effectivePresignTTL() time.Duration {
	if h.presignTTL <= 0 {
		return DefaultPresignTTL
	}
	return h.presignTTL
}

func (h *HTTPHandler) deleteObjectBestEffort(ctx context.Context, letterID, objectKey, op string) {
	if objectKey == "" || h.objects == nil {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := h.objects.Delete(cleanupCtx, objectKey); err != nil {
		log.Printf("letters: object storage cleanup failed op=%s letter_id=%s object_key=%s err=%v", op, letterID, objectKey, err)
	}
}

func writeObjectStorageError(w http.ResponseWriter, op, letterID, objectKey string, err error) {
	log.Printf("letters: object storage error op=%s letter_id=%s object_key=%s err=%v", op, letterID, objectKey, err)
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": ErrObjectStorageUnavailable.Error()})
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	ct := r.Header.Get("Content-Type")
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type deve ser application/json"})
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "corpo da requisição excede o limite"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return false
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return false
	}
	return true
}

func writeStoreError(w http.ResponseWriter, err error) {
	var conflictErr *ConflictError
	switch {
	case errors.As(err, &conflictErr):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error":       conflictErr.Error(),
			"existing_id": conflictErr.ExistingID,
			"competence":  conflictErr.Competence,
		})
	case errors.Is(err, ErrImmutable):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrPDFTooLarge):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		log.Printf("letters store error: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro interno"})
	}
}

func writeExtractError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrMissingConfig):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrUnreadablePDF):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrPDFTooLarge):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": err.Error()})
	case errors.Is(err, ErrInvalidInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	default:
		log.Printf("letters extract error: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": ErrUpstream.Error()})
	}
}

func readUploadedPDF(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxMultipartBodyBytes)
	file, header, err := r.FormFile("file")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": ErrPDFTooLarge.Error()})
			return "", nil, false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "envie um arquivo PDF válido no campo file"})
		return "", nil, false
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, MaxPDFSizeBytes+1))
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": ErrPDFTooLarge.Error()})
			return "", nil, false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "não foi possível ler o arquivo PDF"})
		return "", nil, false
	}

	cleanName, err := ValidatePDF(header.Filename, data)
	if err != nil {
		writeStoreError(w, err)
		return "", nil, false
	}
	return cleanName, data, true
}

// List atende GET /api/letters?year=YYYY&status=all|unread|read|draft.
func (h *HTTPHandler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrUnauthorized.Error()})
		return
	}

	q := r.URL.Query()
	var yearPtr *int
	if rawYear := strings.TrimSpace(q.Get("year")); rawYear != "" {
		y, err := strconv.Atoi(rawYear)
		if err != nil || y < 1900 || y > 9999 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "ano inválido"})
			return
		}
		yearPtr = &y
	}

	status := strings.TrimSpace(q.Get("status"))
	if !IsValidFilterStatus(status) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "filtro de situação inválido"})
		return
	}

	res, err := h.store.List(r.Context(), ListFilter{
		Year:   yearPtr,
		Status: status,
		Role:   user.Role,
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GetSubresource despacha GET /api/letters/by-competence/{competence} e GET /api/letters/{id}/pdf,
// evitando ambiguidade de padrões no http.ServeMux do Go.
func (h *HTTPHandler) GetSubresource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	first := strings.TrimSpace(r.PathValue("first"))
	second := strings.TrimSpace(r.PathValue("second"))
	switch {
	case first == "by-competence":
		h.getByCompetence(w, r, second)
	case second == "pdf":
		h.getPDF(w, r, first)
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": ErrNotFound.Error()})
	}
}

// GetByCompetence atende GET /api/letters/by-competence/{competence}.
func (h *HTTPHandler) GetByCompetence(w http.ResponseWriter, r *http.Request) {
	h.getByCompetence(w, r, strings.TrimSpace(r.PathValue("competence")))
}

func (h *HTTPHandler) getByCompetence(w http.ResponseWriter, r *http.Request, comp string) {
	w.Header().Set("Cache-Control", "no-store")
	if !IsValidCompetence(comp) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "competência inválida"})
		return
	}
	letter, err := h.store.GetByCompetence(r.Context(), comp)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"letter": letter})
}

// GetByID atende GET /api/letters/{id}.
func (h *HTTPHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrUnauthorized.Error()})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}

	var (
		detail LetterDetail
		err    error
	)
	if user.Role == auth.RoleManager {
		detail, err = h.store.GetByID(r.Context(), id, true)
	} else {
		detail, err = h.store.MarkOwnerRead(r.Context(), id)
	}
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"letter": detail})
}

// GetPDF atende GET /api/letters/{id}/pdf.
func (h *HTTPHandler) GetPDF(w http.ResponseWriter, r *http.Request) {
	h.getPDF(w, r, strings.TrimSpace(r.PathValue("id")))
}

func (h *HTTPHandler) getPDF(w http.ResponseWriter, r *http.Request, id string) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrUnauthorized.Error()})
		return
	}
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}

	includeDrafts := user.Role == auth.RoleManager
	meta, err := h.store.GetPDFMeta(r.Context(), id, includeDrafts)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if h.objects == nil {
		writeObjectStorageError(w, "presign_get", id, meta.ObjectKey, errors.New("object store não configurado"))
		return
	}
	presignedURL, err := h.objects.PresignGet(r.Context(), meta.ObjectKey, meta.Filename, h.effectivePresignTTL())
	if err != nil {
		writeObjectStorageError(w, "presign_get", id, meta.ObjectKey, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", presignedURL)
	w.WriteHeader(http.StatusFound)
}

// Create atende POST /api/letters.
func (h *HTTPHandler) Create(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": auth.ErrUnauthorized.Error()})
		return
	}
	var req SaveInput
	if !decodeJSON(w, r, &req) {
		return
	}
	authorName := strings.TrimSpace(user.Name)
	if authorName == "" {
		authorName = strings.TrimSpace(user.Email)
	}
	detail, err := h.store.Create(r.Context(), req, user.ID, authorName)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"letter": detail})
}

// Update atende PUT /api/letters/{id}.
func (h *HTTPHandler) Update(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}
	var req SaveInput
	if !decodeJSON(w, r, &req) {
		return
	}
	detail, err := h.store.Update(r.Context(), id, req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"letter": detail})
}

// Delete atende DELETE /api/letters/{id}.
func (h *HTTPHandler) Delete(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}
	objectKey, err := h.store.Delete(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if objectKey != "" {
		h.deleteObjectBestEffort(r.Context(), id, objectKey, "delete_letter")
	}
	w.WriteHeader(http.StatusNoContent)
}

// PutPDF atende PUT /api/letters/{id}/pdf.
func (h *HTTPHandler) PutPDF(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}
	cleanName, data, ok := readUploadedPDF(w, r)
	if !ok {
		return
	}
	if _, err := h.store.GetByID(r.Context(), id, true); err != nil {
		writeStoreError(w, err)
		return
	}
	objectKey := NewObjectKey(id)
	if h.objects == nil {
		writeObjectStorageError(w, "put_pdf", id, objectKey, errors.New("object store não configurado"))
		return
	}
	if err := h.objects.Put(r.Context(), objectKey, data); err != nil {
		writeObjectStorageError(w, "put_pdf", id, objectKey, err)
		return
	}
	meta, oldKey, err := h.store.UpsertPDFMeta(r.Context(), id, cleanName, objectKey, len(data))
	if err != nil {
		h.deleteObjectBestEffort(r.Context(), id, objectKey, "rollback_put_pdf")
		writeStoreError(w, err)
		return
	}
	if oldKey != "" && oldKey != objectKey {
		h.deleteObjectBestEffort(r.Context(), id, oldKey, "replace_pdf")
	}
	writeJSON(w, http.StatusOK, map[string]any{"pdf": meta})
}

// DeletePDF atende DELETE /api/letters/{id}/pdf.
func (h *HTTPHandler) DeletePDF(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}
	objectKey, err := h.store.DeletePDFMeta(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if objectKey != "" {
		h.deleteObjectBestEffort(r.Context(), id, objectKey, "delete_pdf")
	}
	w.WriteHeader(http.StatusNoContent)
}

// ExtractPDFUpload atende POST /api/letters/extract-pdf.
func (h *HTTPHandler) ExtractPDFUpload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	cleanName, data, ok := readUploadedPDF(w, r)
	if !ok {
		return
	}
	if h.extractor == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": ErrMissingConfig.Error()})
		return
	}
	extracted, err := h.extractor.Extract(r.Context(), cleanName, data)
	if err != nil {
		log.Printf("letters: extract-pdf upload failed filename=%q err=%v", cleanName, err)
		writeExtractError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"extracted": extracted})
}

// ExtractPDFByID atende POST /api/letters/{id}/extract-pdf.
func (h *HTTPHandler) ExtractPDFByID(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": ErrInvalidInput.Error()})
		return
	}
	if h.extractor == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": ErrMissingConfig.Error()})
		return
	}
	meta, err := h.store.GetPDFMeta(r.Context(), id, true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if h.objects == nil {
		writeObjectStorageError(w, "extract_pdf", id, meta.ObjectKey, errors.New("object store não configurado"))
		return
	}
	data, err := h.objects.Get(r.Context(), meta.ObjectKey)
	if err != nil {
		writeObjectStorageError(w, "extract_pdf", id, meta.ObjectKey, err)
		return
	}
	extracted, err := h.extractor.Extract(r.Context(), meta.Filename, data)
	if err != nil {
		log.Printf("letters: extract-pdf by id failed letter_id=%s filename=%q err=%v", id, meta.Filename, err)
		writeExtractError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"extracted": extracted})
}
