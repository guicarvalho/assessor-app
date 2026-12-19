# Tasks: Página de Recomendações

- **Spec:** `specs/005-recommendations-page/spec.md`
- **Plan:** `specs/005-recommendations-page/plan.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task. Tarefas mecânicas são marcadas com `[M]`.

## Phase 1: Setup / Foundational

- [ ] **T001** `[VERIFY-CODE]` Inspecionar `web/style.css` (regras de `.sidebar`, `.nav-list` em mobile e estilos de formulário/cards usados por `web/users.html`) para validar que o 4º item de navegação (`Recomendações`) caiba corretamente no mobile e reaproveite a linguagem visual existente. **Depende de:** —
- [ ] **T002** `[VERIFY-CODE]` Verificar em `cmd/server/*_test.go` se outros arquivos de teste além de `cmd/server/auth_routes_test.go` chamam `newMux` diretamente, mapeando os pontos que precisarão receber o parâmetro `recStore`. **Depende de:** —
- [ ] **T003** Criar `migrations/003_recommendations.sql` com as tabelas `recommendations` e `recommendation_items`, `CHECK` constraints de status/operação/alvo/valor, `ON DELETE CASCADE` nos itens, `created_by_user_id REFERENCES users(id) ON DELETE SET NULL`, `created_by_name` e os índices definidos em `specs/005-recommendations-page/contracts/recommendations-api.md`. **Depende de:** —
- [ ] **T004** `[M]` Atualizar `README.md` documentando a aplicação manual de `migrations/003_recommendations.sql` em bancos existentes e no fluxo de preparação de `assessor_test`. **Depende de:** T003

## Phase 2: Domain & Persistence (`internal/recommendations`)

- [ ] **T005** `[Test]` Criar `internal/recommendations/model_test.go` cobrindo validação de criação e status (FR-002, FR-003, AC-002, AC-003): data obrigatória/formato `YYYY-MM-DD`, lista vazia de itens, ticker vazio após trim, classe inválida e as 11 classes canônicas, `buy` + `total` bloqueado, `sell` com `total` (`amount_brl == null`) vs. valor positivo, `amount_brl` zero/negativo/inválido/>2 casas decimais e status inicial `pending`. **Depende de:** —
- [ ] **T006** Implementar `internal/recommendations/model.go` com tipos de domínio, enums canônicos (`status`, `operation`, `target_type`), lista canônica das 11 classes de ativo e validações de data, entrada e valor decimal BRL usando `math/big.Rat` para passar T005. **Depende de:** T005
- [ ] **T007** `[Test]` Criar `internal/recommendations/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando `assessor_test` com `001` + `002` + `003`) cobrindo criação com múltiplos itens preservando `position`, listagem cronológica (`recommended_date DESC, created_at DESC, id DESC`), filtro por `status`, atualização de `status` (persistência + `updated_at`), exclusão em cascata dos itens e preservação da recomendação/autoria (`created_by_name`) após exclusão do usuário autor (AC-002, AC-004). **Depende de:** T003, T006
- [ ] **T008** Implementar `internal/recommendations/store.go` com a interface `Store` e a implementação PostgreSQL `SQLStore` (`List`, `Create`, `UpdateStatus`, `Delete`) usando transações na criação, para passar T007. **Depende de:** T007

## Phase 3: HTTP API & Routing (`internal/recommendations` + `cmd/server`)

- [ ] **T009** `[Test]` Criar `internal/recommendations/http_test.go` com `Store` fake cobrindo `GET/POST /api/recommendations` e `PATCH/DELETE /api/recommendations/{id}`: respostas `200`/`201`/`204`/`400`/`404`/`413`/`415`, filtro `?status=`, limite de 64 KiB no corpo, `Content-Type: application/json`, status inicial `pending`, autor derivado de `auth.UserFromContext`, DTO conforme `contracts/recommendations-api.md` e `Cache-Control: no-store` (AC-002, AC-003, AC-004). **Depende de:** T006, T008
- [ ] **T010** Implementar `internal/recommendations/http.go` com `HTTPHandler` atendendo todos os endpoints e validações de protocolo para passar T009. **Depende de:** T009
- [ ] **T011** `[Test]` Ampliar `cmd/server/auth_routes_test.go` (e ajustar eventuais chamadores encontrados em T002) cobrindo a matriz de acesso: não autenticado recebe `302 /login` em `/recommendations` e `/recommendations.html`, e `401 JSON` em `/recommendations.js` e `/api/recommendations*` (AC-006); `owner` e `manager` acessam todas as rotas de recomendações com `protectCSRF` nas mutações (AC-001, AC-004); `manager` permanece recebendo `403` em importação, `carteira.csv` e `/users*` (AC-005). **Depende de:** T002, T010
- [ ] **T012** Alterar `cmd/server/main.go` para injetar `recommendations.NewSQLStore(db)` em `newMux` e registrar `/recommendations`, `/recommendations.html`, `/recommendations.js`, `GET/POST /api/recommendations` e `PATCH/DELETE /api/recommendations/{id}` com `requireAuth`, `protectCSRF` e `Cache-Control: no-store`, passando T011. **Depende de:** T011

## Phase 4: Frontend (`web/`)

- [ ] **T013** Criar `web/recommendations.html` e `web/recommendations.js` (seguindo o padrão de `web/users.html` + `web/users.js`, sem `Chart.js` nem `app.js`) com: data padrão hoje, observação opcional, lista dinâmica de itens (`Comprar`/`Vender`, 11 classes canônicas, ticker obrigatório, alvo `Total` ou `R$`), validação client-side e conversão BRL -> decimal canônico, listagem cronológica agrupada, filtro por status (`Todas`, `Pendente`, `Executada`, `Descartada`), troca de status com persistência, exclusão com confirmação, tema, logout e máscara de modo privacidade (`assessor-privacy === '1'` exibindo `R$ ••••` e mantendo `Total` visível) (FR-001 a FR-008, AC-001 a AC-004, AC-007). **Depende de:** T001, T012
- [ ] **T014** `[M]` Adicionar o link **Recomendações** (`/recommendations`) na navegação principal de `web/index.html`, `web/positions.html` e `web/users.html`. **Depende de:** T001
- [ ] **T015** Adicionar estilos mínimos em `web/style.css` para o formulário dinâmico de itens, barra de filtros por status, cards de recomendações e ajuste mobile da navegação com 4 itens, seguindo a linguagem visual existente. **Depende de:** T001, T013, T014
- [ ] **T016** `[Manual]` Validar no navegador (ou via browser automatizado, se disponível): cadastro com `Vender XPLG11 — Total` + `Comprar IMBB11 — R$ 18.500,00` (`FIIs`), persistência após reload, bloqueio de entradas inválidas, filtro/troca de status/exclusão com confirmação e alternância do modo privacidade mascarando `R$ 18.500,00` como `R$ ••••` mantendo `Total` visível (AC-001, AC-002, AC-003, AC-004, AC-007). **Depende de:** T015

## Phase 5: Polish & Quality Checks

- [ ] **T017** Executar `go test ./...` e garantir 100% de passagem sem regressões. **Depende de:** T012
- [ ] **T018** Executar `go vet ./...` sem avisos ou erros. **Depende de:** T012
- [ ] **T019** Executar `docker compose config` para validar a configuração dos serviços. **Depende de:** T003
- [ ] **T020** Executar teste de integração com PostgreSQL descartável `assessor_test` (se Docker estiver disponível no ambiente), aplicando `001`, `002` e `003` e rodando `TEST_DATABASE_URL=... go test ./...` (especialmente `internal/recommendations/store_integration_test.go`). **Depende de:** T008, T017

## Review Fixes Log

<!-- Preenchido apenas se houver lotes de correção pós-revisão: - [X] [HIGH] <achado> -> <correção aplicada> -->
