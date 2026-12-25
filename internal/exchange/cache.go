package exchange

import (
	"context"
	"sync"
	"time"
)

// DefaultCacheTTL define a janela padrão de reutilização da cotação PTAX.
const DefaultCacheTTL = 30 * time.Minute

type cachedRate struct {
	rate      Rate
	expiresAt time.Time
}

// CachedClient guarda em memória as cotações PTAX válidas por um TTL configurável.
type CachedClient struct {
	base    Client
	ttl     time.Duration
	now     func() time.Time
	mu      sync.RWMutex
	gen     uint64
	entries map[string]cachedRate
}

// NewCachedClient cria um cliente PTAX com cache em memória (TTL padrão de 30m).
func NewCachedClient(base Client, ttl time.Duration, now func() time.Time) *CachedClient {
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	if now == nil {
		now = time.Now
	}
	return &CachedClient{
		base:    base,
		ttl:     ttl,
		now:     now,
		entries: make(map[string]cachedRate),
	}
}

// Latest retorna a cotação em cache se válida e dentro do TTL; caso contrário consulta a fonte.
func (c *CachedClient) Latest(ctx context.Context, currency string, date time.Time) (Rate, error) {
	if currency == "BRL" {
		return brlRate(date), nil
	}

	now := c.now()
	c.mu.RLock()
	gen := c.gen
	entry, ok := c.entries[currency]
	c.mu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		return cloneRate(entry.rate), nil
	}

	return c.fetchAndStore(ctx, currency, date, gen, false)
}

// Refresh ignora o cache, consulta a fonte e atualiza a entrada somente se a resposta for válida.
func (c *CachedClient) Refresh(ctx context.Context, currency string, date time.Time) (Rate, error) {
	if currency == "BRL" {
		return brlRate(date), nil
	}

	return c.fetchAndStore(ctx, currency, date, 0, true)
}

func (c *CachedClient) fetchAndStore(ctx context.Context, currency string, date time.Time, gen uint64, isRefresh bool) (Rate, error) {
	rate, err := c.base.Latest(ctx, currency, date)
	if err == nil && isValidRate(rate) {
		c.mu.Lock()
		if isRefresh {
			c.gen++
			c.entries[currency] = cachedRate{
				rate:      cloneRate(rate),
				expiresAt: c.now().Add(c.ttl),
			}
		} else if c.gen == gen {
			c.entries[currency] = cachedRate{
				rate:      cloneRate(rate),
				expiresAt: c.now().Add(c.ttl),
			}
		}
		c.mu.Unlock()
	}
	return cloneRate(rate), err
}

func isValidRate(r Rate) bool {
	return r.Value != nil && r.EffectiveDate != nil
}

func brlRate(date time.Time) Rate {
	v, d := "1", date.Format("2006-01-02")
	return Rate{
		Currency:      "BRL",
		Value:         &v,
		Source:        "Banco Central - PTAX",
		EffectiveDate: &d,
	}
}

func cloneRate(r Rate) Rate {
	out := r
	if r.Value != nil {
		v := *r.Value
		out.Value = &v
	}
	if r.EffectiveDate != nil {
		d := *r.EffectiveDate
		out.EffectiveDate = &d
	}
	return out
}
