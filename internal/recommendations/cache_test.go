package recommendations

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRecommendationsStore struct {
	mu        sync.Mutex
	listCalls int
	listFn    func(ctx context.Context, status string) ([]Recommendation, error)
	createFn  func(ctx context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error)
	updateFn  func(ctx context.Context, id, status string) (Recommendation, error)
	deleteFn  func(ctx context.Context, id string) error
}

func (f *fakeRecommendationsStore) List(ctx context.Context, status string) ([]Recommendation, error) {
	f.mu.Lock()
	f.listCalls++
	fn := f.listFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, status)
	}
	amt := "1000.00"
	return []Recommendation{
		{
			ID:              "rec-1",
			RecommendedDate: "2026-01-10",
			Notes:           "comprar",
			Status:          StatusPending,
			CreatedByName:   "Gestor",
			CreatedAt:       time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
			UpdatedAt:       time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC),
			Items: []Item{
				{
					ID:         "item-1",
					Operation:  OperationBuy,
					AssetClass: "ações",
					Asset:      "PETR4",
					TargetType: TargetAmount,
					AmountBRL:  &amt,
				},
			},
		},
	}, nil
}

func (f *fakeRecommendationsStore) Create(ctx context.Context, in CreateInput, createdByUserID, createdByName string) (Recommendation, error) {
	if f.createFn != nil {
		return f.createFn(ctx, in, createdByUserID, createdByName)
	}
	return Recommendation{ID: "rec-new", Status: StatusPending}, nil
}

func (f *fakeRecommendationsStore) UpdateStatus(ctx context.Context, id, status string) (Recommendation, error) {
	if f.updateFn != nil {
		return f.updateFn(ctx, id, status)
	}
	return Recommendation{ID: id, Status: status}, nil
}

func (f *fakeRecommendationsStore) Delete(ctx context.Context, id string) error {
	if f.deleteFn != nil {
		return f.deleteFn(ctx, id)
	}
	return nil
}

func (f *fakeRecommendationsStore) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls
}

func TestCachedStore_HitMissAndStatusNormalization(t *testing.T) {
	ctx := context.Background()
	base := &fakeRecommendationsStore{}
	cs := NewCachedStore(base)

	if _, err := cs.List(ctx, ""); err != nil {
		t.Fatalf("List('') failed: %v", err)
	}
	if _, err := cs.List(ctx, "   "); err != nil {
		t.Fatalf("List('   ') failed: %v", err)
	}
	if base.calls() != 1 {
		t.Fatalf("expected 1 base call for full list hit, got %d", base.calls())
	}

	if _, err := cs.List(ctx, " pending "); err != nil {
		t.Fatalf("List(' pending ') failed: %v", err)
	}
	if _, err := cs.List(ctx, StatusPending); err != nil {
		t.Fatalf("List(pending) failed: %v", err)
	}
	if base.calls() != 2 {
		t.Fatalf("expected 2 base calls after status hit, got %d", base.calls())
	}

	if _, err := cs.List(ctx, StatusExecuted); err != nil {
		t.Fatalf("List(executed) failed: %v", err)
	}
	if base.calls() != 3 {
		t.Fatalf("expected 3 base calls for distinct status, got %d", base.calls())
	}
}

func TestCachedStore_InvalidStatusNotCached(t *testing.T) {
	ctx := context.Background()
	base := &fakeRecommendationsStore{}
	cs := NewCachedStore(base)

	if _, err := cs.List(ctx, "invalid"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if base.calls() != 0 {
		t.Fatalf("expected invalid status not to hit base store, got %d calls", base.calls())
	}
}

func TestCachedStore_DefensiveCopy(t *testing.T) {
	ctx := context.Background()
	base := &fakeRecommendationsStore{}
	cs := NewCachedStore(base)

	recs1, err := cs.List(ctx, "")
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	recs1[0].Notes = "MUTATED"
	recs1[0].Items[0].Asset = "MUTATED"
	*recs1[0].Items[0].AmountBRL = "9999.99"

	recs2, err := cs.List(ctx, "")
	if err != nil {
		t.Fatalf("List(2) failed: %v", err)
	}
	if recs2[0].Notes != "comprar" {
		t.Fatalf("expected Notes 'comprar', got %q", recs2[0].Notes)
	}
	if recs2[0].Items[0].Asset != "PETR4" {
		t.Fatalf("expected Asset 'PETR4', got %q", recs2[0].Items[0].Asset)
	}
	if *recs2[0].Items[0].AmountBRL != "1000.00" {
		t.Fatalf("expected AmountBRL '1000.00', got %q", *recs2[0].Items[0].AmountBRL)
	}
}

func TestCachedStore_MutationsInvalidateOnlyOnSuccess(t *testing.T) {
	ctx := context.Background()
	dbErr := errors.New("db error")
	base := &fakeRecommendationsStore{}
	cs := NewCachedStore(base)

	warm := func() {
		t.Helper()
		if _, err := cs.List(ctx, ""); err != nil {
			t.Fatalf("List('') failed: %v", err)
		}
		if _, err := cs.List(ctx, StatusPending); err != nil {
			t.Fatalf("List(pending) failed: %v", err)
		}
	}

	// Falhas não invalidam o cache
	warm()
	if base.calls() != 2 {
		t.Fatalf("expected 2 calls after warm, got %d", base.calls())
	}

	base.createFn = func(ctx context.Context, in CreateInput, uid, name string) (Recommendation, error) {
		return Recommendation{}, ErrInvalidInput
	}
	if _, err := cs.Create(ctx, CreateInput{}, "u1", "Gestor"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	base.updateFn = func(ctx context.Context, id, status string) (Recommendation, error) {
		return Recommendation{}, ErrNotFound
	}
	if _, err := cs.UpdateStatus(ctx, "missing", StatusExecuted); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}

	base.deleteFn = func(ctx context.Context, id string) error {
		return dbErr
	}
	if err := cs.Delete(ctx, "rec-1"); !errors.Is(err, dbErr) {
		t.Fatalf("expected dbErr, got %v", err)
	}

	warm()
	if base.calls() != 2 {
		t.Fatalf("expected cache preserved across failed mutations, got %d calls", base.calls())
	}

	// Create com sucesso invalida
	base.createFn = nil
	if _, err := cs.Create(ctx, CreateInput{}, "u1", "Gestor"); err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	warm()
	if base.calls() != 4 {
		t.Fatalf("expected 4 calls after Create, got %d", base.calls())
	}

	// UpdateStatus com sucesso invalida
	base.updateFn = nil
	if _, err := cs.UpdateStatus(ctx, "rec-1", StatusExecuted); err != nil {
		t.Fatalf("UpdateStatus failed: %v", err)
	}
	warm()
	if base.calls() != 6 {
		t.Fatalf("expected 6 calls after UpdateStatus, got %d", base.calls())
	}

	// Delete com sucesso invalida
	base.deleteFn = nil
	if err := cs.Delete(ctx, "rec-1"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	warm()
	if base.calls() != 8 {
		t.Fatalf("expected 8 calls after Delete, got %d", base.calls())
	}
}

func TestCachedStore_GenerationPreventsStaleWrite(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	var call atomic.Int32

	base := &fakeRecommendationsStore{
		listFn: func(ctx context.Context, status string) ([]Recommendation, error) {
			n := call.Add(1)
			if n == 1 {
				close(started)
				<-release
				return []Recommendation{{ID: "old"}}, nil
			}
			return []Recommendation{{ID: "new"}}, nil
		},
	}
	cs := NewCachedStore(base)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		if _, err := cs.List(ctx, ""); err != nil {
			t.Errorf("in-flight List failed: %v", err)
		}
	}()

	<-started
	if err := cs.Delete(ctx, "old"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	close(release)
	wg.Wait()

	recs, err := cs.List(ctx, "")
	if err != nil {
		t.Fatalf("List after invalidation failed: %v", err)
	}
	if len(recs) != 1 || recs[0].ID != "new" {
		t.Fatalf("expected fresh recommendation 'new', got %+v", recs)
	}
}

func TestCachedStore_ConcurrentAccess(t *testing.T) {
	ctx := context.Background()
	base := &fakeRecommendationsStore{}
	cs := NewCachedStore(base)

	statuses := []string{"", StatusPending, StatusExecuted, StatusDiscarded}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				recs, err := cs.List(ctx, statuses[j%len(statuses)])
				if err != nil {
					t.Errorf("concurrent List error: %v", err)
					return
				}
				if len(recs) > 0 {
					recs[0].Notes = fmt.Sprintf("mut-%d", id)
				}
				switch j % 9 {
				case 0:
					_, _ = cs.Create(ctx, CreateInput{}, "u1", "Gestor")
				case 3:
					_, _ = cs.UpdateStatus(ctx, "rec-1", StatusExecuted)
				case 6:
					_ = cs.Delete(ctx, "rec-1")
				}
			}
		}(i)
	}
	wg.Wait()
}
