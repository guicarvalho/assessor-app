package movements

import (
	"context"
	"sync"
)

const maxEntries = 128

// CachedStore decora um movements.Store com cache em memória para consultas List.
type CachedStore struct {
	base    Store
	mu      sync.RWMutex
	gen     uint64
	entries map[ListFilter]ListResult
}

// NewCachedStore cria um decorator com cache em memória e invalidação após InsertBatch bem-sucedido.
func NewCachedStore(base Store) *CachedStore {
	return &CachedStore{
		base:    base,
		entries: make(map[ListFilter]ListResult),
	}
}

// FindExistingHashes delega diretamente ao store subjacente (sem cache).
func (c *CachedStore) FindExistingHashes(ctx context.Context, hashes []string) (map[string]bool, error) {
	return c.base.FindExistingHashes(ctx, hashes)
}

// InsertBatch delega ao store subjacente e invalida o cache somente quando err == nil.
func (c *CachedStore) InsertBatch(ctx context.Context, movements []Movement) (int, error) {
	inserted, err := c.base.InsertBatch(ctx, movements)
	if err == nil {
		c.Invalidate()
	}
	return inserted, err
}

// List retorna o resultado em cache para o filtro normalizado ou consulta o store subjacente.
func (c *CachedStore) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	valid, err := ValidateListFilter(filter)
	if err != nil {
		return ListResult{}, err
	}

	c.mu.RLock()
	gen := c.gen
	if cached, ok := c.entries[valid]; ok {
		out := cloneListResult(cached)
		c.mu.RUnlock()
		return out, nil
	}
	c.mu.RUnlock()

	result, err := c.base.List(ctx, valid)
	if err == nil {
		c.mu.Lock()
		if c.gen == gen {
			if _, exists := c.entries[valid]; !exists && len(c.entries) >= maxEntries {
				// Limpa o mapa ao atingir o teto para limitar memória sem LRU completo.
				c.entries = make(map[ListFilter]ListResult)
			}
			c.entries[valid] = cloneListResult(result)
		}
		c.mu.Unlock()
	}
	return cloneListResult(result), err
}

// Invalidate limpa as entradas cacheadas e avança a geração para descartar escritas concorrentes antigas.
func (c *CachedStore) Invalidate() {
	c.mu.Lock()
	c.gen++
	c.entries = make(map[ListFilter]ListResult)
	c.mu.Unlock()
}

func cloneListResult(in ListResult) ListResult {
	out := ListResult{
		IncomeTotalBRL: in.IncomeTotalBRL,
	}
	if in.Movements != nil {
		out.Movements = make([]Movement, len(in.Movements))
		for i, m := range in.Movements {
			cp := m
			if m.UnitPrice != nil {
				v := *m.UnitPrice
				cp.UnitPrice = &v
			}
			out.Movements[i] = cp
		}
	}
	if in.Tickers != nil {
		out.Tickers = make([]string, len(in.Tickers))
		copy(out.Tickers, in.Tickers)
	}
	return out
}
