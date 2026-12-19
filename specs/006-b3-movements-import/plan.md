# Implementation Plan: Importação de Movimentações da B3

- **Spec:** `specs/006-b3-movements-import/spec.md`
- **Contracts:** `specs/006-b3-movements-import/contracts/movements-api.md`

## Summary

Adicionar o domínio isolado `internal/movements` (parser `.xlsx` da B3, classificação e chave natural, repositório PostgreSQL `Store`/`SQLStore` e `HTTPHandler` com prévia em memória e confirmação explícita), respaldado pela nova tabela `b3_movements` em `migrations/004_movements.sql`, sem alterar `internal/portfolio`, `internal/store`, `portfolio_*` ou `/mcp`. Em `cmd/server/main.go`, registrar as rotas autenticadas de consulta (`/movements`, `/movements.js`, `/api/movements`) para `owner` e `manager`, e as rotas de importação (`/api/movements/import*`) protegidas com `protectCSRF` + `requireOwner`. No frontend, criar a página dedicada `web/movements.html` + `web/movements.js` (upload/prévia/confirmação visível apenas para `owner`, filtros por período/tipo/ativo e total de proventos com modo privacidade) e adicionar o item **Movimentações** na navegação principal.

## Architectural Decisions

- **Decision:** Novo pacote isolado `internal/movements` com interface `Store` + `SQLStore`, parser XLSX e `HTTPHandler` injetados em `newMux`.
  - **Rationale:** Espelha o padrão consolidado de `internal/recommendations` e `internal/auth` (testabilidade unitária dos handlers e da matriz RBAC em `cmd/server/auth_routes_test.go` sem banco) e garante isolamento total das posições consolidadas (FR-009).
  - **Alternatives considered:** Reaproveitar `cmd/server/import.go` e `internal/store` (descartado para não acoplar o extrato de movimentações ao fluxo de retratos/PTAX/CSV/PDF da carteira).
- **Decision:** Parsing de `.xlsx` via `github.com/xuri/excelize/v2`.
  - **Rationale:** Arquivos `.xlsx` reais da B3 podem conter `sharedStrings` com rich text, células esparsas e datas/números formatados por estilo; `excelize/v2` trata essas nuances de OOXML com ~15 linhas de código, reduzindo risco de falhas em exportações reais.
  - **Alternatives considered:** Leitor manual com stdlib `archive/zip` + `encoding/xml` (zero dependências externas, porém maior risco de bordas OOXML em exportações reais da B3).
- **Decision:** Fluxo de importação em duas etapas com prévia em memória por token aleatório (TTL 1h, limpeza oportunista) no `HTTPHandler`, igual a `cmd/server/import.go`.
  - **Rationale:** Atende FR-004 e FR-005 seguindo exatamente o padrão já usado na importação de carteira, sem criar tabela de staging nem complexidade operacional (YAGNI).
  - **Alternatives considered:** Persistir prévias em tabela temporária no PostgreSQL (desnecessário para aplicação local single-instance).
- **Decision:** Deduplicação idempotente via coluna `natural_key_hash text NOT NULL UNIQUE` (SHA-256 dos 8 campos canônicos da chave natural) + `INSERT ... ON CONFLICT (natural_key_hash) DO NOTHING`.
  - **Rationale:** Resolve de forma simples a verificação de duplicatas na prévia (consulta em lote por hash), evita armadilhas de `NULL != NULL` quando `unit_price` vier vazio/`"-"` e deduplica também linhas 100% idênticas dentro do mesmo arquivo (FR-008 e premissa da spec).
  - **Alternatives considered:** `UNIQUE` composto diretamente nas 8 colunas (mais verboso para consulta na prévia e exige tratamento especial para `unit_price NULL`).
- **Decision:** Página dedicada `web/movements.html` + `web/movements.js`, sem acoplar a `web/app.js`, mantendo seção de importação oculta (`hidden`) até `/api/auth/me` confirmar `role === "owner"`.
  - **Rationale:** Segue exatamente `web/recommendations.html` + `web/recommendations.js`, reaproveitando `web/style.css`, tema e `assessor-privacy` (`R$ ••••`), e garante AC-006/AC-007 com enforcement real no backend (`requireOwner`).
  - **Alternatives considered:** Embutir movimentações em `web/positions.html` / `web/app.js` (aumentaria acoplamento e misturaria posições consolidadas com histórico de eventos).

## Affected Areas

| Area / File | Change |
|---|---|
| `go.mod`, `go.sum` | Adicionar dependência `github.com/xuri/excelize/v2` |
| `migrations/004_movements.sql` | Criar tabela `b3_movements` e índices por data, tipo de evento e ticker |
| `internal/movements/model.go` | Criar tipos de domínio, extração de `ticker`, classificação de eventos, normalização numérica/data e cálculo de `natural_key_hash` |
| `internal/movements/xlsx.go` | Criar parser `.xlsx` da B3 com validação de colunas obrigatórias e contagem de linhas novas/duplicadas/não suportadas |
| `internal/movements/store.go` | Criar interface `Store` e `SQLStore` (`FindExistingHashes`, `InsertBatch`, `List`) |
| `internal/movements/http.go` | Criar `HTTPHandler` para `GET /api/movements`, `POST /api/movements/import`, `POST /api/movements/import/{token}/confirm` e `DELETE /api/movements/import/{token}` |
| `cmd/server/main.go` | Injetar `movements.NewSQLStore(db)` em `newMux` e registrar rotas autenticadas e exclusivas de `owner` |
| `cmd/server/auth_routes_test.go` | Estender matriz de acesso para `/movements`, `/movements.js`, `/api/movements` e `/api/movements/import*` |
| `web/movements.html`, `web/movements.js` | Criar página de Movimentações (upload/prévia/confirmação para `owner`, filtros por período/tipo/ativo, tabela e total de proventos) |
| `web/index.html`, `web/positions.html`, `web/recommendations.html`, `web/users.html` | Adicionar link **Movimentações** (`/movements`) na navegação principal |
| `web/style.css` | Adicionar estilos mínimos para área de importação/prévia, barra de filtros e card de total de proventos |
| `README.md` | Documentar aplicação manual de `migrations/004_movements.sql` em bancos existentes e em `assessor_test` |

## Data & Contracts

Ver schema SQL, regras de classificação, matriz de acesso e contratos JSON completos em `specs/006-b3-movements-import/contracts/movements-api.md`.

Não há alteração em `internal/portfolio/*`, `internal/store/*`, `internal/auth/*`, `internal/recommendations/*`, `/mcp` ou nas tabelas existentes (`portfolio_*`, `historical_rates`, `users`, `user_sessions`, `recommendations*`).

## Verification Strategy

- **Unit tests:**
  - `internal/movements/model_test.go`: extração de `ticker` (`"PETR4 - PETROLEO..."` -> `"PETR4"`), classificação de `Transferência - Liquidação` (`Credito` = `buy`, `Debito` = `sell`), proventos (`Dividendo`, `Juros Sobre Capital Próprio`, `Rendimento` = `income`), eventos ignorados (bonificação, desdobramento), parsing de datas e decimais, determinismo de `natural_key_hash` (AC-002, AC-003).
  - `internal/movements/xlsx_test.go`: leitura de `.xlsx` válido em memória, rejeição de arquivo não-`.xlsx`/corrompido e ausência de colunas obrigatórias (AC-004), deduplicação intra-arquivo e contagem de resumo (AC-001, AC-002).
  - `internal/movements/http_test.go`: prévia (`200`), confirmação (`200`), cancelamento (`200`), token inválido/expirado (`404`), arquivo inválido (`400`), filtros `from`/`to`/`type`/`asset` e cálculo de `income_total_brl` (AC-001, AC-004, AC-006).
  - `cmd/server/auth_routes_test.go`: matriz RBAC garantindo que não autenticado recebe `302 /login` em `/movements` e `401` em `/movements.js` e `/api/movements*`; `manager` acessa consulta (`200`) e recebe `403` em `/api/movements/import*`; `owner` acessa tudo (AC-006, AC-007).
- **Integration / E2E tests:**
  - `internal/movements/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando `assessor_test` com `001`..`004`): gravação em lote, reimportação idempotente com período sobreposto sem duplicação (AC-003), filtros combinados por período/tipo/ativo e soma exata de proventos (AC-006), além de verificação de que `portfolio_snapshots`/`portfolio_positions` permanecem inalteradas (AC-005).
- **Quality checks:**
  - `go test ./...`
  - `go vet ./...`
  - `gofmt -l .`
  - `docker compose config`
  - Suíte de integração com `TEST_DATABASE_URL` no banco descartável `assessor_test` aplicando `001`..`004`.

## Verify in Code

- `[VERIFY-CODE]` Conferir em `web/style.css` o comportamento responsivo de `.nav-list` com 5 itens de navegação em viewports mobile.
- `[VERIFY-CODE]` Confirmar os cabeçalhos exatos e representação de células (datas em `DD/MM/YYYY` vs. serial numérico, `Preço unitário` como `"-"` em proventos) em um `.xlsx` real exportado da B3 antes de fechar o parser.
