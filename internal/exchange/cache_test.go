package exchange

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func ptaxResponse(value, date string) string {
	return fmt.Sprintf(`{"value":[{"cotacaoVenda":%s,"dataHoraCotacao":"%s 13:00:00.000"}]}`, value, date)
}

func TestCachedClientHitAndMiss(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(ptaxResponse("5.10", "2024-01-02")))
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, 0, func() time.Time { return now })

	r1, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || r1.Value == nil || *r1.Value != "5.10" || r1.EffectiveDate == nil || *r1.EffectiveDate != "2024-01-02" {
		t.Fatalf("r1=%+v err=%v", r1, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("esperava 1 chamada externa, obteve %d", got)
	}

	// Alterar o ponteiro retornado não pode corromper o cache.
	*r1.Value = "9.99"

	r2, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || r2.Value == nil || *r2.Value != "5.10" {
		t.Fatalf("r2=%+v err=%v", r2, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("esperava cache hit (1 chamada externa), obteve %d", got)
	}
}

func TestCachedClientExpiration(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(ptaxResponse("5.10", "2024-01-02")))
			return
		}
		_, _ = w.Write([]byte(ptaxResponse("5.25", "2024-01-03")))
	}))
	defer server.Close()

	var mu sync.Mutex
	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, 0, func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	})

	r1, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || r1.Value == nil || *r1.Value != "5.10" {
		t.Fatalf("r1=%+v err=%v", r1, err)
	}

	// Antes do TTL padrão (30m) deve continuar em cache.
	mu.Lock()
	now = now.Add(29*time.Minute + 59*time.Second)
	mu.Unlock()
	r2, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || r2.Value == nil || *r2.Value != "5.10" || calls.Load() != 1 {
		t.Fatalf("antes de 30m esperava hit: r2=%+v err=%v calls=%d", r2, err, calls.Load())
	}

	// Após completar 30m deve consultar novamente.
	mu.Lock()
	now = now.Add(1 * time.Second)
	mu.Unlock()
	r3, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || r3.Value == nil || *r3.Value != "5.25" || calls.Load() != 2 {
		t.Fatalf("após 30m esperava nova consulta: r3=%+v err=%v calls=%d", r3, err, calls.Load())
	}
}

func TestCachedClientRefreshBypass(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_, _ = w.Write([]byte(ptaxResponse("5.10", "2024-01-02")))
			return
		}
		_, _ = w.Write([]byte(ptaxResponse("5.40", "2024-01-03")))
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, DefaultCacheTTL, func() time.Time { return now })

	if _, err := cc.Latest(context.Background(), "USD", now); err != nil {
		t.Fatalf("erro inicial: %v", err)
	}

	rRef, err := cc.Refresh(context.Background(), "USD", now)
	if err != nil || rRef.Value == nil || *rRef.Value != "5.40" {
		t.Fatalf("refresh=%+v err=%v", rRef, err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("esperava 2 chamadas após Refresh, obteve %d", got)
	}

	rHit, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || rHit.Value == nil || *rHit.Value != "5.40" || calls.Load() != 2 {
		t.Fatalf("esperava valor atualizado em cache: r=%+v err=%v calls=%d", rHit, err, calls.Load())
	}
}

func TestCachedClientRejectsErrorAndInvalidWithoutPollutingCache(t *testing.T) {
	var mode atomic.Int32 // 0=ok, 1=http500, 2=empty
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		switch mode.Load() {
		case 1:
			http.Error(w, "falha", http.StatusInternalServerError)
		case 2:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"value":[]}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(ptaxResponse("5.10", "2024-01-02")))
		}
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, DefaultCacheTTL, func() time.Time { return now })

	// Erro em cache vazio não deve ser armazenado.
	mode.Store(1)
	if _, err := cc.Latest(context.Background(), "USD", now); err == nil {
		t.Fatal("esperava erro HTTP 500")
	}

	// Resposta vazia (Value == nil && EffectiveDate == nil) em cache vazio não deve ser armazenada.
	mode.Store(2)
	empty, err := cc.Latest(context.Background(), "USD", now)
	if err != nil {
		t.Fatalf("erro inesperado em resposta vazia: %v", err)
	}
	if empty.Value != nil || empty.EffectiveDate != nil {
		t.Fatalf("esperava resposta inválida vazia, obteve %+v", empty)
	}

	// Próxima chamada válida deve popular o cache.
	mode.Store(0)
	okRate, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || okRate.Value == nil || *okRate.Value != "5.10" {
		t.Fatalf("esperava cotação válida: %+v err=%v", okRate, err)
	}

	// Refresh com erro HTTP não deve sobrescrever a entrada válida existente.
	mode.Store(1)
	if _, err := cc.Refresh(context.Background(), "USD", now); err == nil {
		t.Fatal("esperava erro no Refresh com HTTP 500")
	}
	afterErr, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || afterErr.Value == nil || *afterErr.Value != "5.10" {
		t.Fatalf("cache válido foi poluído após erro: %+v err=%v", afterErr, err)
	}

	// Refresh com resposta vazia (err == nil, Value == nil) não deve sobrescrever a entrada válida existente.
	mode.Store(2)
	emptyRef, err := cc.Refresh(context.Background(), "USD", now)
	if err != nil {
		t.Fatalf("erro inesperado no Refresh vazio: %v", err)
	}
	if emptyRef.Value != nil || emptyRef.EffectiveDate != nil {
		t.Fatalf("esperava resposta vazia no Refresh, obteve %+v", emptyRef)
	}
	afterEmpty, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || afterEmpty.Value == nil || *afterEmpty.Value != "5.10" {
		t.Fatalf("cache válido foi poluído após resposta vazia: %+v err=%v", afterEmpty, err)
	}
}

func TestCachedClientBRLNoExternalCall(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "não deveria chamar", http.StatusInternalServerError)
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, DefaultCacheTTL, func() time.Time { return now })

	r, err := cc.Latest(context.Background(), "BRL", now)
	if err != nil || r.Value == nil || *r.Value != "1" || r.EffectiveDate == nil || *r.EffectiveDate != "2024-01-03" {
		t.Fatalf("BRL=%+v err=%v", r, err)
	}
	if calls.Load() != 0 {
		t.Fatalf("esperava 0 chamadas externas para BRL, obteve %d", calls.Load())
	}
}

func TestCachedClientConcurrentAccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(ptaxResponse("5.10", "2024-01-02")))
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, DefaultCacheTTL, func() time.Time { return now })

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				var (
					r   Rate
					err error
				)
				if (id+j)%5 == 0 {
					r, err = cc.Refresh(context.Background(), "USD", now)
				} else {
					r, err = cc.Latest(context.Background(), "USD", now)
				}
				if err != nil || r.Value == nil || *r.Value != "5.10" {
					t.Errorf("concorrência falhou: r=%+v err=%v", r, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestCachedClientSlowLatestDoesNotOverwriteNewerRefresh(t *testing.T) {
	var calls atomic.Int32
	slowStarted := make(chan struct{})
	releaseSlow := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			close(slowStarted)
			<-releaseSlow
			_, _ = w.Write([]byte(ptaxResponse("5.00", "2024-01-02")))
			return
		}
		_, _ = w.Write([]byte(ptaxResponse("5.50", "2024-01-03")))
	}))
	defer server.Close()

	now := time.Date(2024, 1, 3, 12, 0, 0, 0, time.UTC)
	cc := NewCachedClient(Client{HTTP: server.Client(), BaseURL: server.URL}, DefaultCacheTTL, func() time.Time { return now })

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = cc.Latest(context.Background(), "USD", now)
	}()

	<-slowStarted
	rRef, err := cc.Refresh(context.Background(), "USD", now)
	if err != nil || rRef.Value == nil || *rRef.Value != "5.50" {
		t.Fatalf("refresh falhou: r=%+v err=%v", rRef, err)
	}

	close(releaseSlow)
	wg.Wait()

	got, err := cc.Latest(context.Background(), "USD", now)
	if err != nil || got.Value == nil || *got.Value != "5.50" {
		t.Fatalf("Latest lento sobrescreveu Refresh mais novo: got=%+v err=%v", got, err)
	}
}
