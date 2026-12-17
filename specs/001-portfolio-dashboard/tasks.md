# Tasks: Carteira consolidada local

- **Spec:** `specs/001-portfolio-dashboard/spec.md`
- **Plan:** `specs/001-portfolio-dashboard/plan.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task.

## Phase 1: Setup / Foundational

- [ ] **T001** Preparar fixtures representativas da resposta PTAX oficial e registrar moedas não atendidas como pendentes.
- [ ] **T002** Preparar módulo Go, Dockerfile, `compose.yaml` com portas restritas a loopback, persistência PostgreSQL e migrações em `migrations/`.

## Phase 2: Core Implementation

- [ ] **T003** [Test] Cobrir em testes a leitura CSV, campos obrigatórios e opcionais, datas, duplicatas por conta e conflitos de classificação (FR-001, AC-002).
- [ ] **T003a** [Test] Preparar testes de interface de importação, revisão e consulta em desktop e 320 px, incluindo teclado, acessibilidade e console (AC-007), antes das telas.
- [ ] **T004** Implementar template e validação de importação em `web/` e `internal/`, identificando linhas e mantendo dados publicados intactos.
- [ ] **T005** [Test] Cobrir confirmações concorrentes inclusive primeira data, confirmação atômica, cancelamento, reenvio idempotente, substituição da mesma data, contas ausentes e histórico em PostgreSQL (AC-002, AC-005).
- [ ] **T006** Implementar revisão com linhas, erros, avisos, totais e câmbio; confirmação e substituição transacionais em `internal/` e `web/`.
- [ ] **T007** [Test] Cobrir busca sem limite de 30 dias, moedas não listadas, taxas por data, cotação defasada e indisponível, BRL, precisão decimal, arredondamento por posição inclusive meio centavo afastado de zero, ativo em moedas distintas sem somar valores originais e subtotal parcial (AC-003, AC-004).
- [ ] **T008** Implementar obtenção e validação de câmbio oficial, persistência histórica e conversão em `internal/`.
- [ ] **T009** [Test] Cobrir consolidação por ativo e conta, agrupamentos, valores ausentes, percentuais e seleção de data (AC-001, AC-003, AC-005).
- [ ] **T010** Implementar consultas e cálculos compartilhados e dashboard em `internal/` e `web/` (FR-003 a FR-005).
- [ ] **T011** [Test] Cobrir equivalência entre dashboard e MCP para datas e taxas, schemas, ordenação, cursor inválido e paginação com taxas fixas entre páginas mesmo após atualização, ausência de dados e inexistência de escrita (AC-006).
- [ ] **T012** Implementar MCP local de leitura para resumo, posições paginadas e detalhe de ativo usando os cálculos compartilhados (FR-006).
- [ ] **T013** Executar testes e validar importação, revisão e consulta em desktop e 320 px via MCP Playwright, incluindo teclado, acessibilidade relevante e console sem erros (AC-007).

## Phase 3: Polish & Quality Checks

- [ ] **T014** Rodar testes `go test ./...`, incluindo integração com PostgreSQL.
- [ ] **T015** Rodar `go vet ./...`.
- [ ] **T016** Verificar formatação com `gofmt`.
- [ ] **T017** Validar configuração com `docker compose config`.
- [ ] **T018** Documentar inicialização local, importação e conexão MCP no repositório.

## Review Fixes Log

<!-- Preenchido apenas se houver lotes de correção pós-revisão. -->
