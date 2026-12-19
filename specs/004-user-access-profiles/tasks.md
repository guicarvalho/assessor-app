# Tasks: Perfis de Acesso de Usuários

- **Spec:** `specs/004-user-access-profiles/spec.md`
- **Plan:** `specs/004-user-access-profiles/plan.md`

Regra de execução: **Test-First** (escrever teste vermelho antes da implementação). Marcar `[X]` ao concluir cada task.

## Phase 1: Setup / Foundational

- [X] **T001** Adicionar a dependência `golang.org/x/crypto` (para `golang.org/x/crypto/argon2`) em `go.mod` e `go.sum`, pronta para uso pelo helper de senhas.
- [X] **T002** Criar `migrations/002_users_auth.sql` com as tabelas `users`, `user_sessions`, constraints (`CHECK` de `name`, `email` normalizado e `role IN ('owner', 'manager')`, `ON DELETE CASCADE`) e o índice `user_sessions_user_id_idx` conforme `contracts/auth-users-api.md`.
- [X] **T003** Atualizar `compose.yaml` e `.env.example` para declarar e repassar `BOOTSTRAP_OWNER_EMAIL`, `BOOTSTRAP_OWNER_PASSWORD` e `BOOTSTRAP_OWNER_NAME` (opcional) ao servidor (FR-006).

## Phase 2: Password Hashing (`internal/auth/password.go`)

- [X] **T004** [Test] Criar `internal/auth/password_test.go` validando geração de hash no formato PHC `$argon2id$v=19$m=65536,t=3,p=2$<salt_rawstd_b64>$<hash_rawstd_b64>`, aleatoriedade do salt, verificação positiva, recusa de senha incorreta e tratamento de hash malformado.
- [X] **T005** Implementar `internal/auth/password.go` usando `golang.org/x/crypto/argon2`, `base64.RawStdEncoding` e comparação em tempo constante (`crypto/subtle`) para passar T004.

## Phase 3: Auth Store & Bootstrap (`internal/auth/store.go`)

- [X] **T006** [Test] Criar `internal/auth/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando `assessor_test`) cobrindo: bootstrap idempotente e erro quando `users` está vazia sem env vars (FR-006 / AC-002), criação/leitura/remoção de sessão opaca com `token_hash` SHA-256 (FR-001 / AC-001 / AC-005), normalização e unicidade de e-mail para usuário ativo e desativado (AC-006), bloqueio concorrente de remoção/desativação/rebaixamento do último `owner` ativo com `pg_advisory_xact_lock` (AC-007), revogação imediata de sessões ao desativar/excluir/redefinir senha (AC-008), reativação e reutilização de e-mail após exclusão definitiva (AC-009).
- [X] **T007** Implementar `internal/auth/store.go` com bootstrap sob advisory lock, normalização de e-mail (`strings.TrimSpace(strings.ToLower(...))`), CRUD de usuários (`ListUsers`, `CreateUser`, `UpdateUser`, `ResetPassword`, `DeleteUser`), gestão de sessões e guard de último `owner` ativo para passar T006.

## Phase 4: Middleware & Auth/Users HTTP Handlers

- [X] **T008** [Test] Criar `internal/auth/http_test.go` cobrindo `RequireAuth`, `RequireOwner`, `POST /api/auth/login` (`200` com `Set-Cookie: assessor_session`, `400`, `401` genérico para credenciais inválidas ou inativo), `POST /api/auth/logout` (`200` e expiração de cookie), `GET /api/auth/me` (`200`/`401`), `GET/POST /api/users` (`200`/`201`/`400`/`409`), `PATCH /api/users/{id}` (`200`/`400`/`404`/`409`), `POST /api/users/{id}/password` (`200`/`400`/`404`), `DELETE /api/users/{id}` (`200`/`400`/`404`/`409`), ausência de `password_hash` nos payloads e header `Cache-Control: no-store` em `/api/*` (FR-001..FR-005 / AC-001 / AC-003..AC-009).
- [X] **T009** Implementar `internal/auth/middleware.go` com helpers de cookie `assessor_session` (`HttpOnly; SameSite=Lax; Path=/; Max-Age=604800`; `Secure` apenas quando `r.TLS != nil`), leitura do usuário no contexto, `RequireAuth` e `RequireOwner`.
- [X] **T010** Implementar `internal/auth/http.go` com os handlers `/api/auth/*` e `/api/users/*` conforme `contracts/auth-users-api.md` para passar T008.

## Phase 5: Server Routing & Legacy Removal

- [X] **T011** [VERIFY-CODE] Inspecionar `cmd/server/import_test.go` e `cmd/server/import_integration_test.go` para confirmar compatibilidade dos testes existentes ao extrair `newMux` em `cmd/server/main.go`.
- [X] **T012** [Test] Criar `cmd/server/auth_routes_test.go` testando a matriz de acesso completa via `newMux`: `/mcp` permitido sem auth; `/login`, `POST /api/auth/login`, `POST /api/auth/logout` e assets públicos permitidos; `302 /login` ou `401` sem sessão nas rotas protegidas (`/`, `/index.html`, `/positions`, `/positions.html`, `/app.js`, `/api/portfolio`, `/api/portfolio/history`, `/api/dates`, `/api/auth/me`); `403` para `manager` em `/carteira.csv`, `/api/import*`, `/users`, `/users.html`, `/users.js` e `/api/users*`; `404` em `/import` e `/import.html`; acesso liberado para `owner`; `Cache-Control: no-store` em HTML protegido e `/api/*` (FR-001..FR-004 / AC-001 / AC-003 / AC-004).
- [X] **T013** Refatorar `cmd/server/main.go` para executar o bootstrap do primeiro proprietário no startup (falhando explicitamente se `users` estiver vazia e faltar `BOOTSTRAP_OWNER_EMAIL`/`BOOTSTRAP_OWNER_PASSWORD`), extrair `newMux` com allowlist explícita substituindo `http.FileServer(http.Dir("web"))` e remover o redirect `GET /import`, fazendo passar T012 (FR-006 / AC-002).
- [X] **T014** Remover o arquivo legado `web/import.html` (sem rota nem redirect para `/import` ou `/import.html`).

## Phase 6: Web UI (`web/*`)

- [X] **T015** [VERIFY-CODE] Conferir o trecho final de `web/style.css` para encaixar os controles da sidebar (`Usuários`, perfil atual e `Sair`) no desktop e na barra inferior mobile sem quebrar o layout.
- [X] **T016** [Test] Adicionar verificações estáticas em `cmd/server/auth_routes_test.go` (ou subtestes dedicados) garantindo que `web/import.html` não existe, `web/login.html` não carrega `app.js`, e que `web/index.html`, `web/positions.html` e `web/users.html` expõem os hooks/IDs esperados para controle de visibilidade por perfil e logout (AC-001 / AC-004 / AC-005).
- [X] **T017** Criar `web/login.html` e `web/login.js` reaproveitando `style.css` e logos/tema (sem carregar `app.js`) com formulário de e-mail/senha, exibição de erro genérico e redirecionamento pós-login (FR-001 / AC-001).
- [X] **T018** Criar `web/users.html` e `web/users.js` para gestão de usuários exclusiva de `owner`: listar cadastrados, criar novo usuário, alterar perfil, redefinir senha, desativar/reativar e excluir definitivamente com ações separadas e confirmação (FR-005 / AC-003 / AC-006..AC-009).
- [X] **T019** Atualizar `web/index.html`, `web/positions.html`, `web/app.js` e `web/style.css` para ocultar `#open-import` e link `Usuários` até `/api/auth/me` confirmar `owner`, exibir o perfil atual logado e o botão `Sair`, e redirecionar para `/login` em respostas `401` (FR-002 / FR-004 / AC-004 / AC-005).

## Phase 7: Polish & Quality Checks

- [X] **T020** Atualizar `README.md` com documentação das env vars `BOOTSTRAP_OWNER_*`, aplicação manual de `migrations/002_users_auth.sql` em bancos existentes e execução dos testes de integração.
- [X] **T021** Rodar suíte de testes unitários e de rotas (`go test ./...`).
- [X] **T022** Rodar análise estática (`go vet ./...`).
- [ ] **T023** Verificar formatação Go (`gofmt -l .`) e garantir saída vazia.
- [X] **T024** Validar configuração Docker Compose (`docker compose config`).
- [ ] **T025** Executar verificação de integração PostgreSQL aplicando `migrations/001_portfolio.sql` e `migrations/002_users_auth.sql` no banco descartável `assessor_test` e rodando os testes com `TEST_DATABASE_URL` configurado.

## Review Fixes Log

- [X] [HIGH] Body JSON ilimitado, senha sem teto e DoS/OOM em `POST /api/auth/login` -> `http.MaxBytesReader` (64 KiB) com `413`, `MaxPasswordBytes = 1024`, limites superiores em `parseArgonParams` (`m<=256*1024`, `t<=10`, `p<=8`), semáforo de concorrência (8) e rate limiter em memória por IP (`429`) em `internal/auth/http.go` e `internal/auth/password.go`.
- [X] [MEDIUM] CSRF em login/logout e rotas mutáveis -> checagem de `Content-Type: application/json` (`415`) via `mime.ParseMediaType` em `internal/auth/http.go` e `http.NewCrossOriginProtection()` nas rotas mutáveis em `cmd/server/main.go`.
- [X] [MEDIUM] Side-channel de temporização na enumeração de e-mail -> `dummyPasswordHash` executado em `sql.ErrNoRows` e `VerifyPassword` chamado antes de `!u.Active` em `internal/auth/store.go`.
- [X] [LOW] Mapeamento `23505` restrito a `users_email_key` em `internal/auth/store.go` e log de erro de `DeleteSession` no logout em `internal/auth/http.go`.
