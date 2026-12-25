# Implementation Plan: Cache em memória das consultas de tela e cotação PTAX

- **Spec:** `specs/008-screen-query-cache/spec.md`

## Summary

Introduzir uma camada de cache em memória no processo Go usando apenas a stdlib (`sync`, `time`), organizada por domínio independente (**carteira/PTAX**, **movimentações/proventos** e **recomendações**), mantendo **autenticação/sessão** e **Usuários** integralmente ao vivo. Cada domínio usa `sync.RWMutex` com contador de geração (`gen uint64`) para evitar corrida entre leituras em voo e invalidações concorrentes, além de cópia defensiva nos retornos para impedir mutação acidental de dados em cache. Na visão atual da carteira (`date == ""`), a cotação PTAX tem TTL padrão de 30 minutos e o botão **Atualizar** sinaliza bypass (`refresh=1`) sem gravar respostas inválidas em caso de falha.

## Architectural Decisions

- **Decision:** Cache por domínio com wrappers/serviços dedicados em stdlib Go (sem biblioteca externa e sem cache genérico acoplado a HTTP).
  - **Rationale:** `movements.Store` e `recommendations.Store` já são interfaces; decorar cada store (`CachedStore`) permite cachear `List` e invalidar em mutações bem-sucedidas sem alterar `SQLStore` nem `HTTPHandler`. Para carteira e PTAX, um `exchange.CachedClient` (TTL 30m) e um `portfolio.CachedService` (datas, posição atual/histórica e evolução) encapsulam regras específicas de TTL, validação de PTAX e `refresh=1` com mínimo atrito.
  - **Alternatives considered:**
    - *Middleware HTTP genérico de cache de resposta:* descartado porque mistura cache com cabeçalhos de autenticação (`Cache-Control: no-store`), dificulta invalidação granular por domínio e não controla separadamente o TTL da PTAX nem a validação de respostas degradadas.
    - *Dependência externa (ex.: ristretto, bigcache, Redis):* descartada por violar YAGNI e o Out of Scope da spec (instância única, reinício a frio).

- **Decision:** Controle de geração (`gen uint64`) + execução de I/O fora do lock + cópia defensiva nos retornos.
  - **Rationale:** Leituras capturam `gen` sob `RLock`, executam a consulta ao banco/PTAX fora do lock e só gravam no mapa sob `Lock` se `gen` não mudou — eliminando a corrida em que uma consulta lenta iniciada antes de uma importação/edição sobrescreveria o cache após a invalidação. Clonar slices/structs retornados garante segurança sob `-race` mesmo se algum chamador alterar o retorno.
  - **Alternatives considered:**
    - *Manter `Lock` durante a consulta ao banco/PTAX:* descartado porque bloqueia leituras concorrentes e invalidações durante I/O externo.
    - *Singleflight completo:* descartado por YAGNI; em aplicação interna com poucos usuários simultâneos, a proteção por geração já garante consistência sem complexidade adicional.

- **Decision:** Separação de ciclo de vida entre visão atual da carteira (TTL da PTAX + dia de Brasília) e consultas históricas/datas/evolução (sem TTL, invalidação por importação).
  - **Rationale:** A visão atual (`date == ""`) depende da cotação PTAX ao vivo (janela de 30m) e da data corrente de Brasília (`balance_stale`/`rate_stale`). Sem alinhar a expiração do cache da visão atual ao TTL da PTAX e à data de Brasília, o cache de tela serviria cotações vencidas mesmo após a expiração do cache PTAX. Já `dates`, `history` e posições históricas (`date != ""`) não usam PTAX ao vivo e permanecem válidas até nova importação de carteira (para `date != ""`, inclui-se a data corrente de Brasília na verificação de `balance_stale` apenas quando necessário, sem expiração por TTL).
  - **Alternatives considered:**
    - *TTL fixo em todas as telas:* descartado porque expiraria dados históricos estáticos desnecessariamente e poderia manter dados desatualizados após importações.

- **Decision:** Validação estrita antes de gravar no cache e bypass explícito via `GET /api/portfolio?refresh=1` no botão **Atualizar**.
  - **Rationale:** `portfolio.Read` degrada silenciosamente quando o BCB falha (`rate.Value == nil`, warning `rate_missing`, `Complete: false`). Tanto `exchange.CachedClient` quanto `portfolio.CachedService` só gravam no cache quando `err == nil` e todas as cotações obtidas têm `Value != nil && EffectiveDate != nil`. Em `web/app.js`, o clique em **Atualizar** passa `refresh=1` quando na visão atual (`!date`), ignorando o cache da visão atual e da PTAX; se a busca falhar, o comportamento de erro/degradação existente é preservado e o cache não é poluído.
  - **Alternatives considered:**
    - *Novo endpoint `POST /api/portfolio/refresh`:* descartado por introduzir nova rota e CSRF sem necessidade; query param opcional `?refresh=1` em `GET /api/portfolio` é retrocompatível e simples.

- **Decision:** Limite simples de cardinalidade no cache de movimentações (`maxEntries = 128`) e não cachear consultas inválidas ou `not_found`.
  - **Rationale:** `recommendations` tem no máximo 4 chaves válidas e `portfolio` é limitado às datas confirmadas; já `movements` aceita texto livre em `asset`, podendo gerar muitas combinações de filtro. Descartar/limpar o mapa ao atingir o teto e recusar entradas de filtros inválidos ou `not_found` evita crescimento ilimitado de memória sem precisar de LRU.
  - **Alternatives considered:**
    - *LRU completo:* descartado por complexidade desnecessária para o volume de uso interno.

## Affected Areas

| Area / File | Change |
|---|---|
| `internal/exchange/cache.go` (novo) | Criar `CachedClient` (TTL padrão 30m, relógio injetável, `sync.RWMutex`), com `Latest` e `Refresh`, validando `Value != nil && EffectiveDate != nil` antes de gravar no cache. |
| `internal/exchange/cache_test.go` (novo) | Testes unitários de hit/miss, expiração de 30m, `Refresh` forçado, rejeição de respostas inválidas/erro sem poluir cache e acesso concorrente (`-race`). |
| `internal/portfolio/portfolio.go` | Extrair interface mínima `RateClient` (atendida por `exchange.Client` e `exchange.CachedClient`) mantendo `Read` retrocompatível para chamadores existentes (ex.: MCP e testes). |
| `internal/portfolio/cache.go` (novo) | Criar `CachedService` para `Dates`, `Portfolio(ctx, date, forceRefresh)` e `History(ctx, to)` com controle de geração (`Invalidate`), TTL alinhado à PTAX na visão atual, não-cacheamento de `not_found`/PTAX ausente e cópia defensiva dos retornos. |
| `internal/portfolio/http.go` | Adicionar construtores/handlers que aceitam `*CachedService` (mantendo `Handler`/`HistoryHandler` existentes para compatibilidade) e ler query param `refresh=1` (ou `refresh=true`) em `GET /api/portfolio`. |
| `internal/portfolio/cache_test.go` (novo) | Testes unitários cobrindo hit/miss entre usuários, visão histórica sem PTAX, expiração da visão atual, `refresh=1` com sucesso e com falha de PTAX (AC-003/AC-004), invalidação após importação e corrida leitura vs. invalidação. |
| `internal/movements/cache.go` (novo) | Criar `CachedStore` (decorator de `movements.Store`) cacheando `List` por filtro normalizado com teto de entradas, cópia defensiva e invalidação em `InsertBatch` somente quando `err == nil`. |
| `internal/movements/cache_test.go` (novo) | Testes unitários de hit/miss por combinação de filtros, erro de validação não cacheado, invalidação apenas em `InsertBatch` bem-sucedido e concorrência. |
| `internal/recommendations/cache.go` (novo) | Criar `CachedStore` (decorator de `recommendations.Store`) cacheando `List` por status normalizado, cópia defensiva e invalidação em `Create`/`UpdateStatus`/`Delete` somente quando `err == nil`. |
| `internal/recommendations/cache_test.go` (novo) | Testes unitários de hit/miss (completo e por status), invalidação apenas em mutações bem-sucedidas (falhas preservam cache) e concorrência. |
| `cmd/server/import.go` | Adicionar hook `onConfirm func()` em `imports`, disparado somente após `store.Confirm`/`store.Append` retornar `err == nil`, para invalidar o cache de carteira. |
| `cmd/server/main.go` | Instanciar `exchange.CachedClient`, `portfolio.CachedService`, `movements.NewCachedStore` e `recommendations.NewCachedStore`; conectar `/api/dates`, `/api/portfolio`, `/api/portfolio/history` ao serviço cacheado e `imp.onConfirm` a `portfolioCache.Invalidate`. Manter `auth.Store` e rotas `/api/auth/*` e `/api/users/*` sem cache. |
| `cmd/server/auth_routes_test.go` | Ajustar chamada de `newMux` se a assinatura mudar e garantir cobertura de que `/api/auth/me` e `/api/users` permanecem sempre ao vivo e com permissões idênticas (AC-006/AC-007). |
| `web/app.js` | No clique do botão **Atualizar** (`refreshPortfolio`), passar `forceRefresh = true` para `portfolio(...)`, anexando `?refresh=1` em `/api/portfolio` quando na visão atual (`!date`). |

## Data & Contracts

- **Query param interno em `GET /api/portfolio`:** passa a aceitar `refresh=1` (ou `refresh=true`) opcional; ignorado quando `date` histórica é informada. Respostas JSON, códigos HTTP, headers (`Cache-Control: no-store` nas rotas autenticadas) e regras de autorização permanecem idênticos.

## Verification Strategy

- **Unit tests:**
  - `internal/exchange`: cache hit dentro de 30m, expiração após 30m (relógio fake), `Refresh` forçando nova consulta, falha/resposta inválida do BCB preservando comportamento de erro sem gravar entrada inválida no cache, `BRL` sem chamada externa.
  - `internal/portfolio`: cache compartilhado para `Dates`, `Portfolio` (atual e histórico) e `History`; visão histórica sem chamada à PTAX (AC-005); `refresh=1` renovando posição atual e PTAX (AC-003) e não gravando resposta degradada em caso de falha PTAX (AC-004); `Invalidate` limpando apenas carteira e evitando escrita tardia de leitura concorrente; inicialização a frio sem erros (AC-008).
  - `internal/movements`: cache hit/miss por filtro `(from, to, type, asset)` (cobrindo telas Movimentações e Proventos); invalidação somente em `InsertBatch` com sucesso; falha de `InsertBatch` preserva cache.
  - `internal/recommendations`: cache hit/miss para listagem completa e por status; invalidação em `Create`/`UpdateStatus`/`Delete` com sucesso; erros (`ErrNotFound`, `ErrInvalidInput`, erro de DB) preservam cache.
  - `cmd/server`: confirmação de importação de carteira invalida somente carteira (não movimentações/recomendações); `/api/auth/me` e `/api/users` consultam `auth.Store` a cada chamada (AC-007); matriz de permissões owner/manager inalterada (AC-006).
- **Integration / E2E tests:**
  - Validar suíte existente (`go test ./...`), incluindo testes de integração quando `DATABASE_URL` estiver configurada no ambiente, e checar concorrência com `go test -race ./...`.
- **Quality checks:**
  - `go test -race ./...`
  - `go vet ./...`
  - `gofmt -l cmd internal`
  - `make test-web` (`node --test web/income.test.js && node scripts/sync-icons.mjs --check`)
