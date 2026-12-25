package movements

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

type fakeMovementsStore struct {
	mu           sync.Mutex
	listCalls    int
	lastFilter   ListFilter
	listFn       func(ctx context.Context, filter ListFilter) (ListResult, error)
	insertFn     func(ctx context.Context, movements []Movement) (int, error)
	findHashesFn func(ctx context.Context, hashes []string) (map[string]bool, error)
}

func (f *fakeMovementsStore) FindExistingHashes(ctx context.Context, hashes []string) (map[string]bool, error) {
	if f.findHashesFn != nil {
		return f.findHashesFn(ctx, hashes)
	}
	return map[string]bool{}, nil
}

func (f *fakeMovementsStore) InsertBatch(ctx context.Context, movements []Movement) (int, error) {
	if f.insertFn != nil {
		return f.insertFn(ctx, movements)
	}
	return len(movements), nil
}

func (f *fakeMovementsStore) List(ctx context.Context, filter ListFilter) (ListResult, error) {
	f.mu.Lock()
	f.listCalls++
	f.lastFilter = filter
	fn := f.listFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, filter)
	}
	price := "10.50"
	return ListResult{
		Movements: []Movement{
			{
				ID:             "1",
				MovementDate:   "2026-01-10",
				Direction:      DirectionCredit,
				MovementType:   MovementDividend,
				EventType:      EventIncome,
				Ticker:         "ITUB4",
				Product:        "ITUB4 - ITAU UNIBANCO",
				Institution:    "XP",
				Quantity:       "10",
				UnitPrice:      &price,
				OperationValue: "105.00",
			},
		},
		IncomeTotalBRL: "105.00",
		Tickers:        []string{"ITUB4", "PETR4"},
	}, nil
}

func (f *fakeMovementsStore) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls
}

func TestCachedStore_HitMissAndNormalizedFilter(t *testing.T) {
	ctx := context.Background()
	base := &fakeMovementsStore{}
	cs := NewCachedStore(base)

	f1 := ListFilter{From: " 2026-01-01 ", To: "2026-01-31 ", Type: " income", Asset: " ITUB4 "}
	f2 := ListFilter{From: "2026-01-01", To: "2026-01-31", Type: "income", Asset: "ITUB4"}
	fOther := ListFilter{From: "2026-01-01", To: "2026-01-31", Type: "buy", Asset: "ITUB4"}

	res1, err := cs.List(ctx, f1)
	if err != nil {
		t.Fatalf("List(f1) unexpected error: %v", err)
	}
	if base.calls() != 1 {
		t.Fatalf("expected 1 base call, got %d", base.calls())
	}

	res2, err := cs.List(ctx, f2)
	if err != nil {
		t.Fatalf("List(f2) unexpected error: %v", err)
	}
	if base.calls() != 1 {
		t.Fatalf("expected cache hit (1 base call), got %d", base.calls())
	}
	if res1.IncomeTotalBRL != res2.IncomeTotalBRL || len(res2.Movements) != 1 {
		t.Fatalf("unexpected cached result: %+v", res2)
	}

	if _, err := cs.List(ctx, fOther); err != nil {
		t.Fatalf("List(fOther) unexpected error: %v", err)
	}
	if base.calls() != 2 {
		t.Fatalf("expected cache miss for different filter (2 base calls), got %d", base.calls())
	}
}

func TestCachedStore_InvalidFilterNotCached(t *testing.T) {
	ctx := context.Background()
	base := &fakeMovementsStore{}
	cs := NewCachedStore(base)

	invalid := []ListFilter{
		{From: "2026-99-99"},
		{To: "invalid"},
		{From: "2026-02-01", To: "2026-01-01"},
		{Type: "unknown"},
	}
	for _, f := range invalid {
		if _, err := cs.List(ctx, f); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("List(%+v) expected ErrInvalidInput, got %v", f, err)
		}
	}
	if base.calls() != 0 {
		t.Fatalf("expected invalid filters not to hit base store, got %d calls", base.calls())
	}
	cs.mu.RLock()
	entries := len(cs.entries)
	cs.mu.RUnlock()
	if entries != 0 {
		t.Fatalf("expected 0 cached entries, got %d", entries)
	}
}

func TestCachedStore_BaseErrorNotCached(t *testing.T) {
	ctx := context.Background()
	var shouldFail atomic.Bool
	shouldFail.Store(true)
	sentinel := errors.New("db down")

	base := &fakeMovementsStore{
		listFn: func(ctx context.Context, filter ListFilter) (ListResult, error) {
			if shouldFail.Load() {
				return ListResult{}, sentinel
			}
			return ListResult{IncomeTotalBRL: "10.00", Tickers: []string{"VALE3"}}, nil
		},
	}
	cs := NewCachedStore(base)

	if _, err := cs.List(ctx, ListFilter{}); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	shouldFail.Store(false)
	res, err := cs.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("expected success on retry, got %v", err)
	}
	if res.IncomeTotalBRL != "10.00" || base.calls() != 2 {
		t.Fatalf("unexpected retry result=%+v calls=%d", res, base.calls())
	}
}

func TestCachedStore_MaxEntriesEviction(t *testing.T) {
	ctx := context.Background()
	base := &fakeMovementsStore{}
	cs := NewCachedStore(base)

	for i := 0; i < maxEntries; i++ {
		if _, err := cs.List(ctx, ListFilter{Asset: fmt.Sprintf("ASSET%03d", i)}); err != nil {
			t.Fatalf("List(%d) failed: %v", i, err)
		}
	}
	cs.mu.RLock()
	if len(cs.entries) != maxEntries {
		cs.mu.RUnlock()
		t.Fatalf("expected %d entries before overflow, got %d", maxEntries, len(cs.entries))
	}
	cs.mu.RUnlock()

	if _, err := cs.List(ctx, ListFilter{Asset: "OVERFLOW"}); err != nil {
		t.Fatalf("List(overflow) failed: %v", err)
	}
	cs.mu.RLock()
	got := len(cs.entries)
	cs.mu.RUnlock()
	if got != 1 {
		t.Fatalf("expected cache reset to 1 entry after hitting maxEntries, got %d", got)
	}
}

func TestCachedStore_DefensiveCopy(t *testing.T) {
	ctx := context.Background()
	base := &fakeMovementsStore{}
	cs := NewCachedStore(base)

	res1, err := cs.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	res1.Movements[0].Ticker = "MUTATED"
	*res1.Movements[0].UnitPrice = "999.99"
	res1.Tickers[0] = "MUTATED"

	res2, err := cs.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List(2) failed: %v", err)
	}
	if res2.Movements[0].Ticker != "ITUB4" {
		t.Fatalf("expected Ticker ITUB4, got %q", res2.Movements[0].Ticker)
	}
	if *res2.Movements[0].UnitPrice != "10.50" {
		t.Fatalf("expected UnitPrice 10.50, got %q", *res2.Movements[0].UnitPrice)
	}
	if res2.Tickers[0] != "ITUB4" {
		t.Fatalf("expected Tickers[0] ITUB4, got %q", res2.Tickers[0])
	}
}

func TestCachedStore_InsertBatchInvalidatesOnlyOnSuccess(t *testing.T) {
	ctx := context.Background()
	insertErr := errors.New("insert failed")
	base := &fakeMovementsStore{
		insertFn: func(ctx context.Context, movements []Movement) (int, error) {
			return 0, insertErr
		},
	}
	cs := NewCachedStore(base)

	if _, err := cs.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("warm List failed: %v", err)
	}
	if base.calls() != 1 {
		t.Fatalf("expected 1 call, got %d", base.calls())
	}

	if _, err := cs.InsertBatch(ctx, []Movement{{Ticker: "PETR4"}}); !errors.Is(err, insertErr) {
		t.Fatalf("expected insertErr, got %v", err)
	}
	if _, err := cs.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List after failed insert failed: %v", err)
	}
	if base.calls() != 1 {
		t.Fatalf("expected cache preserved on failed InsertBatch, got %d calls", base.calls())
	}

	base.insertFn = func(ctx context.Context, movements []Movement) (int, error) {
		return len(movements), nil
	}
	inserted, err := cs.InsertBatch(ctx, []Movement{{Ticker: "PETR4"}})
	if err != nil || inserted != 1 {
		t.Fatalf("expected inserted=1 err=nil, got %d %v", inserted, err)
	}
	if _, err := cs.List(ctx, ListFilter{}); err != nil {
		t.Fatalf("List after successful insert failed: %v", err)
	}
	if base.calls() != 2 {
		t.Fatalf("expected cache invalidated after successful InsertBatch, got %d calls", base.calls())
	}
}

func TestCachedStore_GenerationPreventsStaleWrite(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	var call atomic.Int32

	base := &fakeMovementsStore{
		listFn: func(ctx context.Context, filter ListFilter) (ListResult, error) {
			n := call.Add(1)
			if n == 1 {
				close(started)
				<-release
				return ListResult{IncomeTotalBRL: "1.00"}, nil
			}
			return ListResult{IncomeTotalBRL: "2.00"}, nil
		},
	}
	cs := NewCachedStore(base)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := cs.List(ctx, ListFilter{}); err != nil {
			t.Errorf("in-flight List failed: %v", err)
		}
	}()

	<-started
	if _, err := cs.InsertBatch(ctx, []Movement{{Ticker: "PETR4"}}); err != nil {
		t.Fatalf("InsertBatch failed: %v", err)
	}
	close(release)
	wg.Wait()

	res, err := cs.List(ctx, ListFilter{})
	if err != nil {
		t.Fatalf("List after invalidation failed: %v", err)
	}
	if res.IncomeTotalBRL != "2.00" {
		t.Fatalf("expected fresh value 2.00, got stale %s", res.IncomeTotalBRL)
	}
}

func TestCachedStore_ConcurrentAccess(t *testing.T) {
	ctx := context.Background()
	base := &fakeMovementsStore{}
	cs := NewCachedStore(base)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				res, err := cs.List(ctx, ListFilter{Asset: fmt.Sprintf("T%d", j%5)})
				if err != nil {
					t.Errorf("concurrent List error: %v", err)
					return
				}
				if len(res.Movements) > 0 {
					res.Movements[0].Ticker = fmt.Sprintf("MUT-%d", id)
				}
				if j%7 == 0 {
					_, _ = cs.InsertBatch(ctx, []Movement{{Ticker: "PETR4"}})
				}
			}
		}(i)
	}
	wg.Wait()
}
