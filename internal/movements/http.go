package movements

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"
)

// MaxUploadBytes limita o upload multipart da planilha da B3 a 10 MiB.
const MaxUploadBytes = 10 << 20

const (
	previewTTL         = time.Hour
	maxPendingPreviews = 16
)

type pendingPreview struct {
	created   time.Time
	movements []Movement
}

// HTTPHandler expõe os endpoints REST de /api/movements.
type HTTPHandler struct {
	store   Store
	mu      sync.Mutex
	pending map[string]pendingPreview
	now     func() time.Time
}

// NewHTTPHandler cria o handler HTTP de movimentações com armazenamento de prévias em memória.
func NewHTTPHandler(store Store) *HTTPHandler {
	return &HTTPHandler{
		store:   store,
		pending: make(map[string]pendingPreview),
		now:     time.Now,
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func shortToken(token string) string {
	if len(token) > 8 {
		return token[:8]
	}
	return token
}

func (h *HTTPHandler) currentTime() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

// List atende GET /api/movements[?from=&to=&type=&asset=].
func (h *HTTPHandler) List(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	filter, err := ValidateListFilter(ListFilter{
		From:  q.Get("from"),
		To:    q.Get("to"),
		Type:  q.Get("type"),
		Asset: q.Get("asset"),
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	result, err := h.store.List(r.Context(), filter)
	if err != nil {
		if errors.Is(err, ErrInvalidInput) {
			log.Printf("movements: list invalid filter err=%v", err)
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		log.Printf("movements: list failed err=%v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao consultar movimentações"})
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// Preview atende POST /api/movements/import gerando uma prévia temporária em memória.
func (h *HTTPHandler) Preview(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)

	if err := r.ParseMultipartForm(MaxUploadBytes); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			log.Printf("movements: preview rejected status=413 err=file exceeds %d bytes", MaxUploadBytes)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "arquivo excede o limite de 10 MiB"})
			return
		}
		log.Printf("movements: preview multipart parse failed err=%v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Selecione um arquivo válido"})
		return
	}

	file, header, err := r.FormFile("arquivo")
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			log.Printf("movements: preview rejected status=413 err=file exceeds %d bytes", MaxUploadBytes)
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "arquivo excede o limite de 10 MiB"})
			return
		}
		log.Printf("movements: preview missing file field err=%v", err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Selecione um arquivo válido"})
		return
	}
	defer file.Close()

	log.Printf("movements: preview started filename=%q size=%d", header.Filename, header.Size)
	parsed, err := ParseXLSX(header.Filename, file)
	if err != nil {
		log.Printf("movements: preview parse failed filename=%q err=%v", header.Filename, err)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	hashes := make([]string, 0, len(parsed.Movements))
	for _, m := range parsed.Movements {
		hashes = append(hashes, m.NaturalKeyHash)
	}
	existing, err := h.store.FindExistingHashes(r.Context(), hashes)
	if err != nil {
		log.Printf("movements: preview dedup lookup failed filename=%q hashes=%d err=%v", header.Filename, len(hashes), err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao verificar duplicatas"})
		return
	}

	newMovements := make([]Movement, 0, len(parsed.Movements))
	existingDupCount := 0
	for _, m := range parsed.Movements {
		if existing[m.NaturalKeyHash] {
			existingDupCount++
			continue
		}
		newMovements = append(newMovements, m)
	}

	summary := ImportSummary{
		NewCount:         len(newMovements),
		DuplicateCount:   parsed.Summary.DuplicateCount + existingDupCount,
		UnsupportedCount: parsed.Summary.UnsupportedCount,
		TotalsByType:     ComputeTotals(newMovements),
	}

	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao criar prévia"})
		return
	}
	token := hex.EncodeToString(tokenBytes)

	now := h.currentTime()
	h.mu.Lock()
	for k, item := range h.pending {
		if now.Sub(item.created) > previewTTL {
			delete(h.pending, k)
		}
	}
	for len(h.pending) >= maxPendingPreviews {
		var oldestKey string
		var oldestTime time.Time
		for k, item := range h.pending {
			if oldestKey == "" || item.created.Before(oldestTime) {
				oldestKey = k
				oldestTime = item.created
			}
		}
		if oldestKey == "" {
			break
		}
		delete(h.pending, oldestKey)
	}
	h.pending[token] = pendingPreview{
		created:   now,
		movements: newMovements,
	}
	h.mu.Unlock()

	log.Printf("movements: preview ready filename=%q token=%s new=%d duplicate=%d unsupported=%d",
		header.Filename, shortToken(token), summary.NewCount, summary.DuplicateCount, summary.UnsupportedCount)

	writeJSON(w, http.StatusOK, map[string]any{
		"token":   token,
		"summary": summary,
	})
}

// Confirm atende POST /api/movements/import/{token}/confirm persistindo a prévia pendente.
func (h *HTTPHandler) Confirm(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.PathValue("token")
	now := h.currentTime()

	h.mu.Lock()
	p, ok := h.pending[token]
	if !ok || now.Sub(p.created) > previewTTL {
		delete(h.pending, token)
		h.mu.Unlock()
		log.Printf("movements: confirm preview not found or expired token=%s", shortToken(token))
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Prévia não encontrada"})
		return
	}
	delete(h.pending, token)
	h.mu.Unlock()

	inserted, err := h.store.InsertBatch(r.Context(), p.movements)
	if err != nil {
		log.Printf("movements: confirm insert failed token=%s count=%d err=%v", shortToken(token), len(p.movements), err)
		h.mu.Lock()
		if _, exists := h.pending[token]; !exists {
			h.pending[token] = p
		}
		h.mu.Unlock()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "erro ao gravar movimentações"})
		return
	}

	log.Printf("movements: confirm succeeded token=%s requested=%d inserted=%d", shortToken(token), len(p.movements), inserted)
	writeJSON(w, http.StatusOK, map[string]int{"inserted": inserted})
}

// Discard atende DELETE /api/movements/import/{token} removendo a prévia sem gravar dados.
func (h *HTTPHandler) Discard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := r.PathValue("token")
	now := h.currentTime()

	h.mu.Lock()
	defer h.mu.Unlock()

	p, ok := h.pending[token]
	if !ok || now.Sub(p.created) > previewTTL {
		delete(h.pending, token)
		log.Printf("movements: discard preview not found or expired token=%s", shortToken(token))
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Prévia não encontrada"})
		return
	}

	delete(h.pending, token)
	log.Printf("movements: discard succeeded token=%s", shortToken(token))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
