package portfolio

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"assessor/internal/brazildate"
	"assessor/internal/exchange"
	"assessor/internal/store"
)

const maxHistoryEntries = 128

type cachedPortfolio struct {
	result    Result
	expiresAt time.Time
	day       string
}

type cachedHistorical struct {
	result Result
	day    string
}

type refresher interface {
	Refresh(ctx context.Context, currency string, date time.Time) (exchange.Rate, error)
}

type refreshRateClient struct {
	base RateClient
}

func (c refreshRateClient) Latest(ctx context.Context, currency string, date time.Time) (exchange.Rate, error) {
	if r, ok := c.base.(refresher); ok {
		return r.Refresh(ctx, currency, date)
	}
	return c.base.Latest(ctx, currency, date)
}

// CachedService armazena em memória datas disponíveis, posições e evolução histórica da carteira.
type CachedService struct {
	rates         RateClient
	ttl           time.Duration
	now           func() time.Time
	readDates     func(ctx context.Context) ([]string, error)
	readPortfolio func(ctx context.Context, date string, client RateClient) (Result, error)
	readHistory   func(ctx context.Context, to string) ([]HistoryPoint, error)

	mu         sync.RWMutex
	gen        uint64
	dates      []string
	datesOK    bool
	current    *cachedPortfolio
	historical map[string]cachedHistorical
	history    map[string][]HistoryPoint
}

// NewCachedService cria o serviço cacheado de carteira com TTL alinhado à PTAX (padrão 30m).
func NewCachedService(db *sql.DB, rates RateClient, ttl time.Duration, now func() time.Time) *CachedService {
	if ttl <= 0 {
		ttl = exchange.DefaultCacheTTL
	}
	if now == nil {
		now = brazildate.Now
	}
	if rates == nil {
		rates = exchange.Client{}
	}
	return &CachedService{
		rates: rates,
		ttl:   ttl,
		now:   now,
		readDates: func(ctx context.Context) ([]string, error) {
			return store.Dates(ctx, db)
		},
		readPortfolio: func(ctx context.Context, date string, client RateClient) (Result, error) {
			return Read(ctx, db, date, client)
		},
		readHistory: func(ctx context.Context, to string) ([]HistoryPoint, error) {
			return ReadHistory(ctx, db, to)
		},
		historical: make(map[string]cachedHistorical),
		history:    make(map[string][]HistoryPoint),
	}
}

// Dates retorna as datas disponíveis reaproveitando o cache até a próxima invalidação.
func (s *CachedService) Dates(ctx context.Context) ([]string, error) {
	s.mu.RLock()
	gen := s.gen
	if s.datesOK {
		out := cloneStrings(s.dates)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	dates, err := s.readDates(ctx)
	if err == nil {
		s.mu.Lock()
		if s.gen == gen {
			s.dates = cloneStrings(dates)
			s.datesOK = true
		}
		s.mu.Unlock()
	}
	return cloneStrings(dates), err
}

// Portfolio retorna a posição atual ou histórica; forceRefresh só se aplica à visão atual (date == "").
func (s *CachedService) Portfolio(ctx context.Context, date string, forceRefresh bool) (Result, error) {
	if date != "" {
		return s.historicalPortfolio(ctx, date)
	}
	return s.currentPortfolio(ctx, forceRefresh)
}

func (s *CachedService) currentPortfolio(ctx context.Context, forceRefresh bool) (Result, error) {
	now := brazildate.At(s.now())
	day := now.Format("2006-01-02")

	s.mu.RLock()
	gen := s.gen
	if !forceRefresh && s.current != nil && now.Before(s.current.expiresAt) && s.current.day == day {
		out := cloneResult(s.current.result)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	client := s.rates
	if forceRefresh {
		client = refreshRateClient{base: s.rates}
	}
	result, err := s.readPortfolio(ctx, "", client)
	if err == nil && isCacheableCurrent(result) {
		storedAt := brazildate.At(s.now())
		s.mu.Lock()
		if s.gen == gen {
			s.current = &cachedPortfolio{
				result:    cloneResult(result),
				expiresAt: storedAt.Add(s.ttl),
				day:       storedAt.Format("2006-01-02"),
			}
		}
		s.mu.Unlock()
	}
	return cloneResult(result), err
}

func (s *CachedService) historicalPortfolio(ctx context.Context, date string) (Result, error) {
	nowDay := brazildate.At(s.now()).Format("2006-01-02")

	s.mu.RLock()
	gen := s.gen
	if cached, ok := s.historical[date]; ok && (cached.day == nowDay || date < cached.day) {
		out := cloneResult(cached.result)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	result, err := s.readPortfolio(ctx, date, s.rates)
	if err == nil && result.Status == "ok" && result.Data != nil {
		storedDay := brazildate.At(s.now()).Format("2006-01-02")
		s.mu.Lock()
		if s.gen == gen {
			s.historical[date] = cachedHistorical{
				result: cloneResult(result),
				day:    storedDay,
			}
		}
		s.mu.Unlock()
	}
	return cloneResult(result), err
}

// History retorna a evolução histórica até a data informada usando cache por filtro.
func (s *CachedService) History(ctx context.Context, to string) ([]HistoryPoint, error) {
	s.mu.RLock()
	gen := s.gen
	if cached, ok := s.history[to]; ok {
		out := cloneHistory(cached)
		s.mu.RUnlock()
		return out, nil
	}
	s.mu.RUnlock()

	points, err := s.readHistory(ctx, to)
	if err == nil {
		s.mu.Lock()
		if s.gen == gen {
			if _, exists := s.history[to]; !exists && len(s.history) >= maxHistoryEntries {
				s.history = make(map[string][]HistoryPoint)
			}
			s.history[to] = cloneHistory(points)
		}
		s.mu.Unlock()
	}
	return cloneHistory(points), err
}

// Invalidate limpa todo o cache de carteira e avança a geração para descartar escritas concorrentes antigas.
func (s *CachedService) Invalidate() {
	s.mu.Lock()
	s.gen++
	s.dates = nil
	s.datesOK = false
	s.current = nil
	s.historical = make(map[string]cachedHistorical)
	s.history = make(map[string][]HistoryPoint)
	s.mu.Unlock()
}

func isCacheableCurrent(r Result) bool {
	if r.Status != "ok" || r.Data == nil || !r.Data.Complete {
		return false
	}
	for _, rate := range r.Rates {
		if rate.Value == nil || rate.EffectiveDate == nil {
			return false
		}
	}
	return true
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneStrings(in []string) []string {
	if in == nil {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneHistory(in []HistoryPoint) []HistoryPoint {
	if in == nil {
		return nil
	}
	out := make([]HistoryPoint, len(in))
	for i, p := range in {
		out[i] = HistoryPoint{
			DataBase: p.DataBase,
			ValueBRL: cloneStringPtr(p.ValueBRL),
			Complete: p.Complete,
		}
	}
	return out
}

func cloneResult(in Result) Result {
	out := Result{
		Version:  in.Version,
		Status:   in.Status,
		DataBase: cloneStringPtr(in.DataBase),
		Mode:     in.Mode,
	}
	if in.Rates != nil {
		out.Rates = make([]exchange.Rate, len(in.Rates))
		for i, r := range in.Rates {
			out.Rates[i] = exchange.Rate{
				Currency:      r.Currency,
				Value:         cloneStringPtr(r.Value),
				Source:        r.Source,
				EffectiveDate: cloneStringPtr(r.EffectiveDate),
			}
		}
	}
	if in.Warnings != nil {
		out.Warnings = make([]Warning, len(in.Warnings))
		copy(out.Warnings, in.Warnings)
	}
	if in.Data != nil {
		d := &Data{
			TotalBRL:         cloneStringPtr(in.Data.TotalBRL),
			KnownSubtotalBRL: in.Data.KnownSubtotalBRL,
			Complete:         in.Data.Complete,
		}
		if in.Data.Groups != nil {
			d.Groups = make([]Group, len(in.Data.Groups))
			for i, g := range in.Data.Groups {
				d.Groups[i] = Group{
					Dimension: g.Dimension,
					Label:     g.Label,
					ValueBRL:  g.ValueBRL,
					Percent:   cloneStringPtr(g.Percent),
				}
			}
		}
		if in.Data.Positions != nil {
			d.Positions = make([]Position, len(in.Data.Positions))
			for i, p := range in.Data.Positions {
				cp := Position{
					AssetID:  p.AssetID,
					Asset:    p.Asset,
					Class:    p.Class,
					Issuer:   cloneStringPtr(p.Issuer),
					Country:  cloneStringPtr(p.Country),
					ValueBRL: cloneStringPtr(p.ValueBRL),
				}
				if p.OriginalValues != nil {
					cp.OriginalValues = make([]Original, len(p.OriginalValues))
					copy(cp.OriginalValues, p.OriginalValues)
				}
				if p.Accounts != nil {
					cp.Accounts = make([]Account, len(p.Accounts))
					for j, a := range p.Accounts {
						cp.Accounts[j] = Account{
							Institution:   a.Institution,
							Account:       a.Account,
							Currency:      a.Currency,
							Quantity:      cloneStringPtr(a.Quantity),
							AveragePrice:  cloneStringPtr(a.AveragePrice),
							ValueOriginal: a.ValueOriginal,
							ValueBRL:      cloneStringPtr(a.ValueBRL),
						}
					}
				}
				d.Positions[i] = cp
			}
		}
		out.Data = d
	}
	return out
}
