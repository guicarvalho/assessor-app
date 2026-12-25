package portfolio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"assessor/internal/brazildate"
	"assessor/internal/exchange"
)

type fakeRateClient struct {
	mu           sync.Mutex
	latestCalls  int
	refreshCalls int
	rate         exchange.Rate
	err          error
}

func (f *fakeRateClient) Latest(_ context.Context, currency string, date time.Time) (exchange.Rate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.latestCalls++
	if currency == "BRL" {
		v, d := "1", date.Format("2006-01-02")
		return exchange.Rate{Currency: "BRL", Value: &v, Source: "Banco Central - PTAX", EffectiveDate: &d}, nil
	}
	return f.rate, f.err
}

func (f *fakeRateClient) Refresh(_ context.Context, currency string, date time.Time) (exchange.Rate, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refreshCalls++
	if currency == "BRL" {
		v, d := "1", date.Format("2006-01-02")
		return exchange.Rate{Currency: "BRL", Value: &v, Source: "Banco Central - PTAX", EffectiveDate: &d}, nil
	}
	return f.rate, f.err
}

func (f *fakeRateClient) counts() (latest, refresh int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.latestCalls, f.refreshCalls
}

func strPtr(v string) *string { return &v }

func sampleOKResult(date, mode, rateVal, effectiveDate, totalBRL string) Result {
	issuer := "Banco X"
	country := "BR"
	qty := "10"
	avg := "100.00"
	valBRL := totalBRL
	pct := "100.00"
	return Result{
		Version:  1,
		Status:   "ok",
		DataBase: strPtr(date),
		Mode:     mode,
		Rates: []exchange.Rate{
			{Currency: "USD", Value: strPtr(rateVal), Source: "Banco Central - PTAX", EffectiveDate: strPtr(effectiveDate)},
		},
		Warnings: []Warning{},
		Data: &Data{
			TotalBRL:         strPtr(totalBRL),
			KnownSubtotalBRL: totalBRL,
			Complete:         true,
			Groups: []Group{
				{Dimension: "classe", Label: "Ações", ValueBRL: totalBRL, Percent: &pct},
			},
			Positions: []Position{
				{
					AssetID:        "a1",
					Asset:          "ATIV1",
					Class:          "Ações",
					Issuer:         &issuer,
					Country:        &country,
					OriginalValues: []Original{{Currency: "USD", Value: "100.00"}},
					ValueBRL:       &valBRL,
					Accounts: []Account{
						{
							Institution:   "Corretora",
							Account:       "001",
							Currency:      "USD",
							Quantity:      &qty,
							AveragePrice:  &avg,
							ValueOriginal: "100.00",
							ValueBRL:      &valBRL,
						},
					},
				},
			},
		},
	}
}

func TestCachedServiceColdStartAndSharedHits(t *testing.T) {
	var datesCalls, portfolioCalls, historyCalls atomic.Int32
	rc := &fakeRateClient{
		rate: exchange.Rate{Currency: "USD", Value: strPtr("5.00"), Source: "Banco Central - PTAX", EffectiveDate: strPtr("2025-05-10")},
	}
	now := time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)

	svc := NewCachedService(nil, rc, exchange.DefaultCacheTTL, func() time.Time { return now })
	svc.readDates = func(context.Context) ([]string, error) {
		datesCalls.Add(1)
		return []string{"2025-05-10", "2025-05-01"}, nil
	}
	svc.readPortfolio = func(ctx context.Context, date string, client RateClient) (Result, error) {
		portfolioCalls.Add(1)
		if date == "" {
			r, _ := client.Latest(ctx, "USD", brazildate.At(now))
			return sampleOKResult("2025-05-10", "current", *r.Value, *r.EffectiveDate, "500.00"), nil
		}
		return sampleOKResult(date, "historical", "4.90", date, "490.00"), nil
	}
	svc.readHistory = func(_ context.Context, to string) ([]HistoryPoint, error) {
		historyCalls.Add(1)
		return []HistoryPoint{
			{DataBase: "2025-05-01", ValueBRL: strPtr("480.00"), Complete: true},
			{DataBase: "2025-05-10", ValueBRL: strPtr("500.00"), Complete: true},
		}, nil
	}

	// Inicialização a frio + acesso por dois usuários distintos compartilham o mesmo cache.
	d1, err := svc.Dates(context.Background())
	if err != nil || len(d1) != 2 {
		t.Fatalf("dates1=%v err=%v", d1, err)
	}
	d2, err := svc.Dates(context.Background())
	if err != nil || len(d2) != 2 || datesCalls.Load() != 1 {
		t.Fatalf("esperava hit em Dates: d2=%v err=%v calls=%d", d2, err, datesCalls.Load())
	}

	p1, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || p1.Status != "ok" || *p1.Data.TotalBRL != "500.00" {
		t.Fatalf("p1=%+v err=%v", p1, err)
	}
	p2, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p2.Data.TotalBRL != "500.00" || portfolioCalls.Load() != 1 {
		t.Fatalf("esperava hit na visão atual: p2=%+v err=%v calls=%d", p2, err, portfolioCalls.Load())
	}

	// Visão histórica não deve chamar a PTAX (AC-005).
	h1, err := svc.Portfolio(context.Background(), "2025-05-01", false)
	if err != nil || h1.Mode != "historical" || *h1.Data.TotalBRL != "490.00" {
		t.Fatalf("h1=%+v err=%v", h1, err)
	}
	h2, err := svc.Portfolio(context.Background(), "2025-05-01", false)
	if err != nil || *h2.Data.TotalBRL != "490.00" || portfolioCalls.Load() != 2 {
		t.Fatalf("esperava hit na visão histórica: h2=%+v err=%v calls=%d", h2, err, portfolioCalls.Load())
	}
	if latest, refresh := rc.counts(); latest != 1 || refresh != 0 {
		t.Fatalf("visão histórica não deveria chamar PTAX: latest=%d refresh=%d", latest, refresh)
	}

	hist1, err := svc.History(context.Background(), "")
	if err != nil || len(hist1) != 2 {
		t.Fatalf("hist1=%v err=%v", hist1, err)
	}
	hist2, err := svc.History(context.Background(), "")
	if err != nil || len(hist2) != 2 || historyCalls.Load() != 1 {
		t.Fatalf("esperava hit em History: hist2=%v err=%v calls=%d", hist2, err, historyCalls.Load())
	}
}

func TestCachedServiceCurrentExpirationTTLAndBrazilDay(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	// 2025-05-11 02:45 UTC = 2025-05-10 23:45 BRT
	now := time.Date(2025, 5, 11, 2, 45, 0, 0, time.UTC)

	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})
	svc.readPortfolio = func(_ context.Context, _ string, _ RateClient) (Result, error) {
		n := calls.Add(1)
		total := "500.00"
		if n == 2 {
			total = "510.00"
		}
		if n >= 3 {
			total = "520.00"
		}
		return sampleOKResult("2025-05-10", "current", "5.00", "2025-05-10", total), nil
	}

	p1, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p1.Data.TotalBRL != "500.00" {
		t.Fatalf("p1=%+v err=%v", p1, err)
	}

	// Mudança de dia em Brasília (2025-05-11 00:05 BRT = 03:05 UTC) antes de completar 30m.
	mu.Lock()
	now = time.Date(2025, 5, 11, 3, 5, 0, 0, time.UTC)
	mu.Unlock()
	p2, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p2.Data.TotalBRL != "510.00" || calls.Load() != 2 {
		t.Fatalf("esperava expiração na troca de dia de Brasília: total=%v err=%v calls=%d", p2.Data.TotalBRL, err, calls.Load())
	}

	// 29m59s depois deve continuar em cache.
	mu.Lock()
	now = now.Add(29*time.Minute + 59*time.Second)
	mu.Unlock()
	p3, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p3.Data.TotalBRL != "510.00" || calls.Load() != 2 {
		t.Fatalf("antes de 30m esperava hit: total=%v err=%v calls=%d", p3.Data.TotalBRL, err, calls.Load())
	}

	// Após completar 30m deve expirar.
	mu.Lock()
	now = now.Add(1 * time.Second)
	mu.Unlock()
	p4, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p4.Data.TotalBRL != "520.00" || calls.Load() != 3 {
		t.Fatalf("após 30m esperava expiração: total=%v err=%v calls=%d", p4.Data.TotalBRL, err, calls.Load())
	}
}

func TestCachedServiceRefreshAndDegradedFailureDoesNotPolluteCache(t *testing.T) {
	rc := &fakeRateClient{
		rate: exchange.Rate{Currency: "USD", Value: strPtr("5.00"), Source: "Banco Central - PTAX", EffectiveDate: strPtr("2025-05-10")},
	}
	now := time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)

	svc := NewCachedService(nil, rc, exchange.DefaultCacheTTL, func() time.Time { return now })
	svc.readPortfolio = func(ctx context.Context, _ string, client RateClient) (Result, error) {
		r, err := client.Latest(ctx, "USD", brazildate.At(now))
		if err != nil || r.Value == nil {
			// Espelha degradação de portfolio.Read quando a PTAX falha.
			return Result{
				Status:   "ok",
				DataBase: strPtr("2025-05-10"),
				Mode:     "current",
				Rates:    []exchange.Rate{{Currency: "USD", Source: "Banco Central - PTAX"}},
				Warnings: []Warning{{Code: "rate_missing", Message: "Cotação de USD indisponível"}},
				Data:     &Data{Complete: false, KnownSubtotalBRL: "0.00", Groups: []Group{}, Positions: []Position{}},
			}, nil
		}
		total := "500.00"
		if *r.Value == "5.50" {
			total = "550.00"
		}
		return sampleOKResult("2025-05-10", "current", *r.Value, *r.EffectiveDate, total), nil
	}

	// Popula cache inicial com PTAX 5.00.
	p1, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *p1.Data.TotalBRL != "500.00" {
		t.Fatalf("p1=%+v err=%v", p1, err)
	}

	// Refresh com nova cotação válida deve renovar posição e cache (AC-003).
	rc.mu.Lock()
	rc.rate = exchange.Rate{Currency: "USD", Value: strPtr("5.50"), Source: "Banco Central - PTAX", EffectiveDate: strPtr("2025-05-10")}
	rc.mu.Unlock()

	p2, err := svc.Portfolio(context.Background(), "", true)
	if err != nil || *p2.Data.TotalBRL != "550.00" {
		t.Fatalf("esperava refresh para 550.00: p2=%+v err=%v", p2, err)
	}
	if _, refresh := rc.counts(); refresh != 1 {
		t.Fatalf("esperava 1 chamada de Refresh na PTAX, obteve %d", refresh)
	}

	// Refresh com falha na PTAX não pode gravar resposta degradada no cache (AC-004).
	rc.mu.Lock()
	rc.err = errors.New("BCB indisponível")
	rc.mu.Unlock()

	pDegraded, err := svc.Portfolio(context.Background(), "", true)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if pDegraded.Data.Complete || len(pDegraded.Warnings) != 1 || pDegraded.Warnings[0].Code != "rate_missing" {
		t.Fatalf("esperava resposta degradada preservada: %+v", pDegraded)
	}

	pCached, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || !pCached.Data.Complete || *pCached.Data.TotalBRL != "550.00" {
		t.Fatalf("cache válido foi poluído pela falha PTAX: %+v err=%v", pCached, err)
	}
}

func TestCachedServiceDoesNotCacheNotFoundOrMissingRate(t *testing.T) {
	var calls atomic.Int32
	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		return time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)
	})

	svc.readPortfolio = func(_ context.Context, date string, _ RateClient) (Result, error) {
		n := calls.Add(1)
		if date == "2025-01-01" && n == 1 {
			return Result{Status: "not_found", Mode: "historical", Rates: []exchange.Rate{}, Warnings: []Warning{}}, nil
		}
		if date == "" && n == 2 {
			return Result{
				Status:   "ok",
				DataBase: strPtr("2025-05-10"),
				Mode:     "current",
				Rates:    []exchange.Rate{{Currency: "USD", Source: "Banco Central - PTAX"}},
				Warnings: []Warning{{Code: "rate_missing", Message: "Cotação de USD indisponível"}},
				Data:     &Data{Complete: false, Groups: []Group{}, Positions: []Position{}},
			}, nil
		}
		return sampleOKResult("2025-05-10", "current", "5.00", "2025-05-10", "500.00"), nil
	}

	// not_found não deve ser cacheado.
	r1, _ := svc.Portfolio(context.Background(), "2025-01-01", false)
	if r1.Status != "not_found" {
		t.Fatalf("esperava not_found, obteve %s", r1.Status)
	}

	// PTAX ausente em cache vazio não deve ser cacheada.
	r2, _ := svc.Portfolio(context.Background(), "", false)
	if r2.Data.Complete {
		t.Fatal("esperava resposta incompleta")
	}

	// Próxima chamada atual deve consultar novamente e cachear a resposta válida.
	r3, _ := svc.Portfolio(context.Background(), "", false)
	if r3.Status != "ok" || !r3.Data.Complete || calls.Load() != 3 {
		t.Fatalf("esperava nova consulta após PTAX ausente: status=%s complete=%v calls=%d", r3.Status, r3.Data.Complete, calls.Load())
	}

	// Chamada seguinte para historical também não deve ter servido not_found cacheado.
	r4, _ := svc.Portfolio(context.Background(), "2025-01-01", false)
	if r4.Status != "ok" || calls.Load() != 4 {
		t.Fatalf("not_found foi cacheado indevidamente: status=%s calls=%d", r4.Status, calls.Load())
	}
}

func TestCachedServiceDefensiveCopy(t *testing.T) {
	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		return time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)
	})
	svc.readDates = func(context.Context) ([]string, error) {
		return []string{"2025-05-10"}, nil
	}
	svc.readPortfolio = func(_ context.Context, _ string, _ RateClient) (Result, error) {
		return sampleOKResult("2025-05-10", "current", "5.00", "2025-05-10", "500.00"), nil
	}
	svc.readHistory = func(_ context.Context, _ string) ([]HistoryPoint, error) {
		return []HistoryPoint{{DataBase: "2025-05-10", ValueBRL: strPtr("500.00"), Complete: true}}, nil
	}

	d, _ := svc.Dates(context.Background())
	d[0] = "MUTATED"
	d2, _ := svc.Dates(context.Background())
	if d2[0] != "2025-05-10" {
		t.Fatalf("Dates corrompido: %v", d2)
	}

	p, _ := svc.Portfolio(context.Background(), "", false)
	*p.DataBase = "MUTATED"
	*p.Rates[0].Value = "99.99"
	*p.Data.TotalBRL = "0.00"
	*p.Data.Positions[0].Accounts[0].ValueBRL = "0.00"
	p2, _ := svc.Portfolio(context.Background(), "", false)
	if *p2.DataBase != "2025-05-10" || *p2.Rates[0].Value != "5.00" || *p2.Data.TotalBRL != "500.00" || *p2.Data.Positions[0].Accounts[0].ValueBRL != "500.00" {
		t.Fatalf("Portfolio corrompido: %+v", p2)
	}

	h, _ := svc.History(context.Background(), "")
	*h[0].ValueBRL = "0.00"
	h2, _ := svc.History(context.Background(), "")
	if *h2[0].ValueBRL != "500.00" {
		t.Fatalf("History corrompido: %+v", h2)
	}
}

func TestCachedServiceInvalidatePreventsStaleWrite(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32

	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		return time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)
	})
	svc.readPortfolio = func(_ context.Context, _ string, _ RateClient) (Result, error) {
		n := calls.Add(1)
		if n == 1 {
			close(started)
			<-release
			return sampleOKResult("2025-05-10", "current", "5.00", "2025-05-10", "100.00"), nil
		}
		return sampleOKResult("2025-05-10", "current", "5.00", "2025-05-10", "999.00"), nil
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = svc.Portfolio(context.Background(), "", false)
	}()

	<-started
	svc.Invalidate()
	close(release)
	wg.Wait()

	// Como a leitura lenta iniciou antes de Invalidate, ela não deve ter gravado 100.00 no cache.
	got, err := svc.Portfolio(context.Background(), "", false)
	if err != nil || *got.Data.TotalBRL != "999.00" {
		t.Fatalf("escrita tardia sobrescreveu cache após Invalidate: total=%v err=%v", got.Data.TotalBRL, err)
	}
}

func TestCachedHandlerRefreshQueryParsing(t *testing.T) {
	rc := &fakeRateClient{
		rate: exchange.Rate{Currency: "USD", Value: strPtr("5.00"), Source: "Banco Central - PTAX", EffectiveDate: strPtr("2025-05-10")},
	}
	now := time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)
	svc := NewCachedService(nil, rc, exchange.DefaultCacheTTL, func() time.Time { return now })
	svc.readPortfolio = func(ctx context.Context, date string, client RateClient) (Result, error) {
		if date == "" {
			r, _ := client.Latest(ctx, "USD", brazildate.At(now))
			return sampleOKResult("2025-05-10", "current", *r.Value, *r.EffectiveDate, "500.00"), nil
		}
		return sampleOKResult(date, "historical", "4.90", date, "490.00"), nil
	}
	h := CachedHandler(svc)

	// Data inválida continua retornando 400.
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, httptest.NewRequest(http.MethodGet, "/api/portfolio?date=bad", nil))
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, obteve %d", recBad.Code)
	}

	// refresh=1 na visão atual força Refresh na PTAX.
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/api/portfolio?refresh=1", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("refresh=1 retornou HTTP %d", rec1.Code)
	}
	var out Result
	if err := json.Unmarshal(rec1.Body.Bytes(), &out); err != nil || out.Status != "ok" {
		t.Fatalf("json inválido: %v body=%s", err, rec1.Body.String())
	}
	if _, refresh := rc.counts(); refresh != 1 {
		t.Fatalf("esperava 1 Refresh com refresh=1, obteve %d", refresh)
	}

	// refresh=true na visão atual também força Refresh na PTAX.
	recTrue := httptest.NewRecorder()
	h.ServeHTTP(recTrue, httptest.NewRequest(http.MethodGet, "/api/portfolio?refresh=true", nil))
	if recTrue.Code != http.StatusOK {
		t.Fatalf("refresh=true retornou HTTP %d", recTrue.Code)
	}
	if _, refresh := rc.counts(); refresh != 2 {
		t.Fatalf("esperava 2 Refresh com refresh=true, obteve %d", refresh)
	}

	// refresh=1 em data histórica deve ser ignorado (sem chamada à PTAX).
	recHist := httptest.NewRecorder()
	h.ServeHTTP(recHist, httptest.NewRequest(http.MethodGet, "/api/portfolio?date=2025-05-01&refresh=1", nil))
	if recHist.Code != http.StatusOK {
		t.Fatalf("histórico com refresh=1 retornou HTTP %d", recHist.Code)
	}
	if latest, refresh := rc.counts(); latest != 0 || refresh != 2 {
		t.Fatalf("refresh em data histórica não deveria chamar PTAX: latest=%d refresh=%d", latest, refresh)
	}
}

func TestCachedServiceHistoryRespectsMaxEntries(t *testing.T) {
	var calls atomic.Int32
	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		return time.Date(2025, 5, 10, 12, 0, 0, 0, time.UTC)
	})
	svc.readHistory = func(_ context.Context, to string) ([]HistoryPoint, error) {
		calls.Add(1)
		return []HistoryPoint{{DataBase: to, ValueBRL: strPtr("100.00"), Complete: true}}, nil
	}

	base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxHistoryEntries; i++ {
		to := base.AddDate(0, 0, i).Format("2006-01-02")
		if _, err := svc.History(context.Background(), to); err != nil {
			t.Fatalf("history(%s) falhou: %v", to, err)
		}
	}
	if got := len(svc.history); got != maxHistoryEntries {
		t.Fatalf("esperava %d entradas em history, obteve %d", maxHistoryEntries, got)
	}

	// Ao exceder o limite, o mapa deve ser limpo antes de gravar a nova entrada.
	extra := base.AddDate(0, 0, maxHistoryEntries).Format("2006-01-02")
	if _, err := svc.History(context.Background(), extra); err != nil {
		t.Fatalf("history(%s) falhou: %v", extra, err)
	}
	if got := len(svc.history); got != 1 {
		t.Fatalf("esperava reset do mapa history para 1 entrada, obteve %d", got)
	}
}

func TestCachedServiceHistoricalRevalidatesTodayOnBrazilDayRollover(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	// 2025-05-11 02:50 UTC = 2025-05-10 23:50 BRT
	now := time.Date(2025, 5, 11, 2, 50, 0, 0, time.UTC)
	svc := NewCachedService(nil, &fakeRateClient{}, exchange.DefaultCacheTTL, func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})
	svc.readPortfolio = func(_ context.Context, date string, _ RateClient) (Result, error) {
		n := calls.Add(1)
		total := "500.00"
		if n >= 2 {
			total = "500.00"
		}
		res := sampleOKResult(date, "historical", "5.00", date, total)
		if n >= 2 {
			res.Warnings = []Warning{{Code: "balance_stale", Message: "Saldo desatualizado"}}
		}
		return res, nil
	}

	// Consulta snapshot de "hoje" (2025-05-10) em modo histórico.
	p1, err := svc.Portfolio(context.Background(), "2025-05-10", false)
	if err != nil || len(p1.Warnings) != 0 {
		t.Fatalf("esperava snapshot sem balance_stale antes da meia-noite: %+v err=%v", p1, err)
	}
	// Hit no mesmo dia em Brasília.
	if _, err := svc.Portfolio(context.Background(), "2025-05-10", false); err != nil || calls.Load() != 1 {
		t.Fatalf("esperava hit no mesmo dia BRT: calls=%d err=%v", calls.Load(), err)
	}

	// Após a meia-noite em Brasília (2025-05-11 00:05 BRT = 03:05 UTC), deve revalidar.
	mu.Lock()
	now = time.Date(2025, 5, 11, 3, 5, 0, 0, time.UTC)
	mu.Unlock()
	p2, err := svc.Portfolio(context.Background(), "2025-05-10", false)
	if err != nil || calls.Load() != 2 || len(p2.Warnings) != 1 || p2.Warnings[0].Code != "balance_stale" {
		t.Fatalf("esperava revalidação após virada BRT: calls=%d warnings=%+v err=%v", calls.Load(), p2.Warnings, err)
	}
}
