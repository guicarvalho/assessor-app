# Tasks: Cache em memória das consultas de tela e cotação PTAX

- **Spec:** `specs/008-screen-query-cache/spec.md`
- **Plan:** `specs/008-screen-query-cache/plan.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task.

## Phase 1: Setup / Foundational

- [X] **T001** Extrair a interface mínima `RateClient` em `internal/portfolio/portfolio.go` (atendida por `exchange.Client` e `exchange.CachedClient`), mantendo `Read` retrocompatível para chamadores existentes (MCP e testes). Critério de pronto: compilação preservada sem alterar comportamento de `Read`.

## Phase 2: Exchange PTAX Cache

- [X] **T002** [Test] Criar testes unitários em `internal/exchange/cache_test.go` cobrindo hit/miss de `Latest`, expiração após TTL padrão de 30m com relógio injetável, bypass via `Refresh`, rejeição de erro ou resposta inválida (`Value == nil || EffectiveDate == nil`) sem poluir o cache, `BRL` sem chamada externa e acesso concorrente sob `-race` (FR-004, FR-005, AC-001, AC-003, AC-004, AC-008).
- [X] **T003** Implementar `CachedClient` em `internal/exchange/cache.go` com TTL padrão de 30m, relógio injetável, `sync.RWMutex`, métodos `Latest` e `Refresh`, e validação estrita (`err == nil`, `Value != nil && EffectiveDate != nil`) antes de gravar no cache.

## Phase 3: Portfolio & Overview Cache

- [X] **T004** [Test] Criar testes unitários em `internal/portfolio/cache_test.go` cobrindo cache compartilhado entre usuários para `Dates`, `Portfolio` (atual e histórico) e `History`; visão histórica sem chamada à PTAX (AC-005); expiração da visão atual alinhada ao TTL da PTAX e à data de Brasília; `refresh=1` renovando posição atual e PTAX (AC-003) e não gravando resposta degradada em falha da PTAX (AC-004); não-cacheamento de `not_found`/PTAX ausente; cópia defensiva; inicialização a frio sem erros (AC-008); e `Invalidate` com proteção por geração evitando escrita tardia de leitura concorrente (FR-001, FR-004, FR-005, FR-006, AC-001, AC-002).
- [X] **T005** Implementar `CachedService` em `internal/portfolio/cache.go` para `Dates`, `Portfolio(ctx, date, forceRefresh)` e `History(ctx, to)` com contador de geração (`gen uint64`), I/O fora do lock, cópia defensiva nos retornos, TTL alinhado à PTAX na visão atual e validação antes de gravar no cache.
- [X] **T006** Atualizar `internal/portfolio/http.go` adicionando construtores/handlers que aceitam `*CachedService` (mantendo `Handler`/`HistoryHandler` existentes para compatibilidade) e lendo o query param opcional `refresh=1` (ou `refresh=true`) em `GET /api/portfolio`, ignorando-o quando `date` histórica for informada.

## Phase 4: Movements & Recommendations Caches

- [X] **T007** [Test] Criar testes unitários em `internal/movements/cache_test.go` cobrindo hit/miss por filtro normalizado `(from, to, type, asset)` (telas Movimentações e Proventos), filtros inválidos não cacheados, limpeza do mapa ao atingir `maxEntries = 128`, cópia defensiva, invalidação somente quando `InsertBatch` retorna `err == nil` (falhas preservam o cache) e acesso concorrente sob `-race` (FR-002, FR-006, AC-001, AC-002, AC-008).
- [X] **T008** Implementar `CachedStore` em `internal/movements/cache.go` (decorator de `movements.Store`) com contador de geração (`gen uint64`), teto `maxEntries = 128`, cópia defensiva, não-cacheamento de consultas inválidas e invalidação em `InsertBatch` apenas quando `err == nil`.
- [X] **T009** [Test] Criar testes unitários em `internal/recommendations/cache_test.go` cobrindo hit/miss para listagem completa e filtro por status, invalidação somente quando `Create`/`UpdateStatus`/`Delete` retornam `err == nil` (erros como `ErrNotFound`, `ErrInvalidInput` e falha de DB preservam o cache), cópia defensiva e acesso concorrente sob `-race` (FR-003, FR-006, AC-001, AC-002, AC-008).
- [X] **T010** Implementar `CachedStore` em `internal/recommendations/cache.go` (decorator de `recommendations.Store`) com contador de geração (`gen uint64`), cópia defensiva e invalidação em `Create`/`UpdateStatus`/`Delete` apenas quando `err == nil`.

## Phase 5: Server Wiring, Auth Boundary & Frontend Refresh

- [X] **T011** [Test] Atualizar `cmd/server/auth_routes_test.go` (ajustando a chamada de `newMux` se a assinatura mudar) para validar que `/api/auth/me` e `/api/users` consultam `auth.Store` sempre ao vivo sem cache, que as permissões owner/manager permanecem idênticas e que a confirmação de importação de carteira invalida somente o cache de carteira (FR-006, FR-007, AC-002, AC-006, AC-007).
- [X] **T012** Adicionar o hook `onConfirm func()` em `imports` no arquivo `cmd/server/import.go`, acionado exclusivamente após `store.Confirm`/`store.Append` retornar `err == nil`.
- [X] **T013** Atualizar `cmd/server/main.go` para instanciar `exchange.CachedClient`, `portfolio.CachedService`, `movements.NewCachedStore` e `recommendations.NewCachedStore`; conectar `/api/dates`, `/api/portfolio` e `/api/portfolio/history` ao serviço cacheado e `imp.onConfirm` a `portfolioCache.Invalidate`; manter `auth.Store`, `/api/auth/*` e `/api/users/*` sem cache.
- [X] **T014** Atualizar `web/app.js` para que o clique no botão **Atualizar** (`refreshPortfolio`) passe `forceRefresh = true` para `portfolio(...)`, anexando `?refresh=1` em `/api/portfolio` quando na visão atual (`!date`).

## Phase 6: Polish & Quality Checks

- [X] **T015** Rodar `go test ./...` (`make test-go`) e validar ausência de data races com `go test -race ./...`.
- [X] **T016** Rodar `make test-web` (`node --test web/income.test.js && node scripts/sync-icons.mjs --check`).
- [X] **T017** Rodar `go vet ./...` (`make vet`).
- [X] **T018** Rodar `gofmt -l cmd internal` e garantir saída vazia (verificação de formatação).
- [X] **T019** Rodar `go build -o bin/server ./cmd/server` (`make build`).

## Review Fixes Log

- [X] [MEDIUM] `internal/portfolio/cache.go`: `s.history[to]` sem teto de entradas -> adicionado `maxHistoryEntries = 128` com reset do mapa ao atingir o limite e teste `TestCachedServiceHistoryRespectsMaxEntries`.
- [X] [LOW] `internal/portfolio/cache.go`: `historicalPortfolio` não revalidava virada do dia de Brasília para `balance_stale` -> armazenado `day` em `cachedHistorical` e revalidação quando `date >= nowDay && cached.day != nowDay`, com teste `TestCachedServiceHistoricalRevalidatesTodayOnBrazilDayRollover`.
- [X] [LOW] `internal/exchange/cache.go`: `fetchAndStore` sem proteção por `gen uint64` entre `Latest` lento e `Refresh` concorrente mais novo -> adicionado `gen uint64` incrementado em `Refresh` válido e checado em `Latest`, com teste `TestCachedClientSlowLatestDoesNotOverwriteNewerRefresh`.
