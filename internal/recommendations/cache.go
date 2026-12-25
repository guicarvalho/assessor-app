package recommendations

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// CachedStore decora um recommendations.Store com cache em memória para consultas List.
type CachedStore struct {
	base    Store
	mu      sync.RWMutex
	gen     uint64
	entries map[string][]Recommendation
}

// NewCachedStore cria um decorator com cache em memória e invalidação após mutações bem-sucedidas.
func NewCachedStore(base Store) *CachedStore {
	return &CachedStore{
		base:    base,
		entries: make(map[string][]Recommendation),
	}
}

// List retorna as recomendações em cache para o status normalizado ou consulta o store subjacente.
func (c *CachedStore) List(ctx context.Context, status string) ([]Recommendation, error) {
	key := strings.TrimSpace(status)
	if key != "" && !IsValidStatus(key) {
		return nil, fmt.Errorf("%w: status inválido", ErrInvalidInput)
	}

	c.mu.RLock()
	gen := c.gen
	if cached, ok := c.entries[key]; ok {
		out := cloneRecommendations(cached)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	recs, err := c.base.List(ctx, key)
	if err == nil {
		c.mu.Lock()
		if c.gen == gen {
			c.entries[key] = cloneRecommendations(recs)
		}
		c.mu.Unlock()
	}
	return cloneRecommendations(recs), err
}

// Create delega ao store subjacente e invalida o cache somente quando err == nil.
func (c *CachedStore) Create(ctx context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error) {
	rec, err := c.base.Create(ctx, in, createdByUserID, createdByName)
	if err == nil {
		c.Invalidate()
	}
	return rec, err
}

// UpdateStatus delega ao store subjacente e invalida o cache somente quando err == nil.
func (c *CachedStore) UpdateStatus(ctx context.Context, id, status string) (Recommendation, error) {
	rec, err := c.base.UpdateStatus(ctx, id, status)
	if err == nil {
		c.Invalidate()
	}
	return rec, err
}

// Delete delega ao store subjacente e invalida o cache somente quando err == nil.
func (c *CachedStore) Delete(ctx context.Context, id string) error {
	err := c.base.Delete(ctx, id)
	if err == nil {
		c.Invalidate()
	}
	return err
}

// Invalidate limpa as entradas cacheadas e avança a geração para descartar escritas concorrentes antigas.
func (c *CachedStore) Invalidate() {
	c.mu.Lock()
	c.gen++
	c.entries = make(map[string][]Recommendation)
	c.mu.Unlock()
}

func cloneRecommendations(in []Recommendation) []Recommendation {
	if in == nil {
		return nil
	}
	out := make([]Recommendation, len(in))
	for i, r := range in {
		cp := r
		if r.Items != nil {
			cp.Items = make([]Item, len(r.Items))
			for j, it := range r.Items {
				itCopy := it
				if it.AmountBRL != nil {
					v := *it.AmountBRL
					itCopy.AmountBRL = &v
				}
				cp.Items[j] = itCopy
			}
		}
		out[i] = cp
	}
	return out
}
