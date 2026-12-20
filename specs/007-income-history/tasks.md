# Tasks: Histórico de proventos recebidos

- **Spec:** `specs/007-income-history/spec.md`
- **Plan:** `specs/007-income-history/plan.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task.

## Phase 1: Setup / Foundational

- [X] **T001** Aplicar as skills `frontend-design`, `web-design-guidelines` e `impeccable` ao desenho da página e aos ajustes visuais.
- [X] **T002** [Test] Em `cmd/server/main_test.go`, cobrir acesso autenticado e não autenticado à nova página e ao script, mantendo as permissões das movimentações (FR-004, AC-005).
- [X] **T003** Registrar página e script em `cmd/server/main.go` sob `requireAuth` para passar T002.

## Phase 2: Core Implementation

- [X] **T004** [Test] Criar teste automatizado apropriado ao ambiente para filtros combinados, os três subtipos, soma decimal exata, ordenação mensal e recorte vazio (FR-002, FR-003, FR-005; AC-002 a AC-004).
- [X] **T005** Criar `web/income.js` para consultar `/api/movements` com `type=income`, `from`, `to` e `asset`; filtrar `movement_type`, agregar `operation_value` por `movement_date` com aritmética inteira escalada e ordenar meses com registros, passando T004.
- [X] **T006** [Test] Cobrir histórico com data, ticker, tipo e valor, tratamento de texto externo, estados vazio e erro, e consistência entre tabela e gráfico (FR-001 a FR-003, FR-005; AC-001 a AC-004).
- [X] **T007** Criar `web/income.html` e completar `web/income.js` com filtros, tabela, gráfico Chart.js, estados de carregamento, vazio e erro, formatação BRL e modo de privacidade, passando T006; inserir dados externos como texto.
- [X] **T008** Acrescentar navegação em `web/*.html`, reutilizar componentes e ajustar somente estilos necessários em `web/style.css`; atualizar `web/sw.js` se a política de cache existente exigir.

## Phase 3: Polish & Quality Checks

- [X] **T009** Validar via MCP Playwright a rota em desktop e 320px: fluxo, filtros, gráfico, privacidade, estado vazio, acessibilidade relevante e console sem erros. Página servida localmente com API simulada; autenticação coberta por testes de rota.
- [X] **T010** Rodar `go test ./...`; testes PostgreSQL ignorados porque `TEST_DATABASE_URL` não está definida.
- [X] **T011** Rodar `go vet ./...`.
- [X] **T012** Verificar a formatação Go com `gofmt`.
- [X] **T013** Rodar `docker compose config`.

## Review Fixes Log

- Revisão: adicionados teste de filtros combinados e ajustes de acesso aos controles da navegação em telas curtas e estreitas.
