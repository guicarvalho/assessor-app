# Tasks: Importação de Movimentações da B3

- **Spec:** `specs/006-b3-movements-import/spec.md`
- **Plan:** `specs/006-b3-movements-import/plan.md`
- **Contracts:** `specs/006-b3-movements-import/contracts/movements-api.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task.

## Phase 1: Setup / Foundational

- [X] **T001** Adicionar a dependência `github.com/xuri/excelize/v2` em `go.mod` e `go.sum` (`go get github.com/xuri/excelize/v2`), conforme decisão arquitetural fechada em `specs/006-b3-movements-import/plan.md`.
- [X] **T002** [P] Criar `migrations/004_movements.sql` com a tabela `b3_movements` e os índices `b3_movements_date_idx`, `b3_movements_event_date_idx` e `b3_movements_ticker_date_idx`, exatamente conforme o schema delta em `specs/006-b3-movements-import/contracts/movements-api.md`.

## Phase 2: Domain Model & XLSX Parser (`internal/movements`)

- [X] **T003** [Test] Criar `internal/movements/model_test.go` cobrindo extração de `ticker` (`"PETR4 - PETROLEO..."` -> `"PETR4"`), classificação de `event_type` (`Transferência - Liquidação` com `Credito` = `buy` e `Debito` = `sell`; `Dividendo`, `Juros Sobre Capital Próprio` e `Rendimento` = `income`; demais eventos ignorados), parsing de datas e decimais (incluindo `unit_price` vazio/`"-"`), preservação de `operation_value` líquido e determinismo de `natural_key_hash` (FR-006, FR-007, FR-008, AC-002, AC-003).
- [X] **T004** Implementar `internal/movements/model.go` com tipos de domínio, constantes de classificação, extração de `ticker`, normalização numérica/data e cálculo SHA-256 canônico de `natural_key_hash` para passar `T003`.
- [X] **T005** [Test] Criar `internal/movements/xlsx_test.go` cobrindo leitura de `.xlsx` válido construído em memória, rejeição de arquivo não-`.xlsx`/corrompido e ausência das 8 colunas obrigatórias, classificação de tipos suportados/não suportados, deduplicação intra-arquivo e geração do resumo (`new_count`, `duplicate_count`, `unsupported_count`, `totals_by_type`) (FR-003, FR-004, AC-001, AC-002, AC-004).
- [X] **T006** Implementar `internal/movements/xlsx.go` usando `github.com/xuri/excelize/v2` para validar extensão/integridade/colunas obrigatórias, converter linhas suportadas e contabilizar linhas não suportadas e duplicadas para passar `T005`. (`[VERIFY-CODE]`: confirmar cabeçalhos exatos, representação de datas `DD/MM/YYYY` vs. serial numérico e `Preço unitário` como `"-"` em proventos em um `.xlsx` real exportado da B3.)

## Phase 3: PostgreSQL Store (`internal/movements/store.go`)

- [X] **T007** [Test] Criar `internal/movements/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando o banco `assessor_test` com `001`..`004` aplicadas) cobrindo `FindExistingHashes`, `InsertBatch` com reimportação idempotente de período sobreposto (`ON CONFLICT (natural_key_hash) DO NOTHING`), `List` com filtros combinados (`from`, `to`, `type`, `asset`), cálculo exato de `income_total_brl`, retorno de `tickers` distintos e verificação de que `portfolio_snapshots`/`portfolio_positions` permanecem inalteradas (FR-008, FR-009, FR-010, FR-011, AC-003, AC-005, AC-006).
- [X] **T008** Implementar `internal/movements/store.go` com interface `Store` e `SQLStore` (`FindExistingHashes`, `InsertBatch`, `List`) em conformidade com `migrations/004_movements.sql` e `specs/006-b3-movements-import/contracts/movements-api.md` para passar `T007`.

## Phase 4: HTTP Handlers & RBAC Routing (`internal/movements`, `cmd/server`)

- [X] **T009** [Test] Criar `internal/movements/http_test.go` (usando `Store` fake em memória) cobrindo `POST /api/movements/import` (prévia `200`, arquivo inválido/colunas ausentes `400`, limite de 10 MiB `413`), `POST /api/movements/import/{token}/confirm` (gravação `200`, token inválido/expirado `404` e remoção após confirmação), `DELETE /api/movements/import/{token}` (descarte `200`, token inexistente `404`) e `GET /api/movements` (filtros `from`/`to`/`type`/`asset`, `400` para parâmetros inválidos, `income_total_brl` e `tickers`) (FR-001, FR-003, FR-004, FR-005, FR-010, FR-011, AC-001, AC-004, AC-006).
- [X] **T010** Implementar `internal/movements/http.go` com `HTTPHandler` e armazenamento de prévias em memória por token aleatório (TTL 1h, limpeza oportunista) para passar `T009`.
- [X] **T011** [Test] Estender `cmd/server/auth_routes_test.go` cobrindo a matriz RBAC e CSRF de `/movements`, `/movements.html`, `/movements.js`, `GET /api/movements`, `POST /api/movements/import`, `POST /api/movements/import/{token}/confirm` e `DELETE /api/movements/import/{token}` (não autenticado: `302 /login` nas páginas e `401` em JS/API; `manager`: `200` na consulta e `403` em `/api/movements/import*`; `owner`: acesso total com `protectCSRF` e `Cache-Control: no-store`) (FR-002, FR-010, AC-006, AC-007).
- [X] **T012** Atualizar `cmd/server/main.go` para injetar `movements.NewSQLStore(db)` em `newMux` e registrar as rotas autenticadas de consulta e as rotas de importação protegidas com `protectCSRF` + `requireOwner`, passando `T011`.

## Phase 5: Frontend & Documentation (`web/`, `README.md`)

- [X] **T013** [P] Criar `web/movements.html` e `web/movements.js` reaproveitando `web/style.css`, tema e `assessor-privacy` (`R$ ••••`), mantendo a seção de upload/prévia/confirmação/cancelamento `hidden` até `/api/auth/me` confirmar `role === "owner"`, com filtros por período/tipo/ativo, tabela de movimentações e card de total de proventos no recorte filtrado (FR-001, FR-002, FR-004, FR-005, FR-010, FR-011, AC-001, AC-006, AC-007).
- [X] **T014** [P] Adicionar o item de navegação **Movimentações** (`/movements`) em `web/index.html`, `web/positions.html`, `web/recommendations.html` e `web/users.html`.
- [X] **T015** Atualizar `web/style.css` com estilos mínimos para área de importação/prévia, barra de filtros e card de total de proventos. (`[VERIFY-CODE]`: conferir comportamento responsivo de `.nav-list` com 5 itens em viewports mobile.)
- [X] **T016** [P] Atualizar `README.md` documentando a aplicação manual de `migrations/004_movements.sql` em bancos existentes e em `assessor_test`.

## Phase 6: Polish & Quality Checks

- [X] **T017** Rodar suíte de testes unitários com `go test ./...`.
- [X] **T018** Rodar verificação estática com `go vet ./...`.
- [X] **T019** Verificar formatação Go com `gofmt -l .` (saída vazia esperada).
- [X] **T020** Validar configuração de containers com `docker compose config`.
- [X] **T021** Rodar testes de integração com `TEST_DATABASE_URL` apontando para o banco descartável `assessor_test` (com migrations `001`..`004` aplicadas).

## Review Fixes Log

- [X] [HIGH] `internal/movements/xlsx.go:64` sem limites de descompactação no `excelize.OpenReader` -> passado `excelize.Options{UnzipSizeLimit: 32 << 20, UnzipXMLSizeLimit: 16 << 20}`.
- [X] [MEDIUM] `internal/movements/http.go:147-156` `h.pending` sem limite máximo -> adicionado `maxPendingPreviews = 16` com evicção das prévias mais antigas após limpar expiradas (coberto por `TestHTTPPreviewMaxPendingEvictsOldest`).
- [X] [MEDIUM] `internal/movements/http.go:170-185` `h.mu.Lock()` mantido durante `h.store.InsertBatch` -> token reivindicado/removido sob lock, `InsertBatch` executado sem lock e entrada restaurada sob lock em caso de erro se não substituída (coberto por `TestHTTPConfirmReleasesLockAndRestoresOnError`).
- [X] [LOW] `go.mod` com `github.com/xuri/excelize/v2` marcado como `// indirect` -> executado `go mod tidy`.
- [X] [LOW] `web/movements.js` branch morta `summary.sample_rows`, `#mov-income-total` não mascarado no init com `privacyOn=true` e prévia mantida em `404` no `confirmImport()` -> branch removida, máscara aplicada no init, `err.status` propagado em `request()` e `clearPreview()` chamado em `404`.
