# Implementation Plan: Perfis de Acesso de Usuários

- **Spec:** `specs/004-user-access-profiles/spec.md`
- **Contracts:** `specs/004-user-access-profiles/contracts/auth-users-api.md`

## Summary

Adicionar autenticação por sessão opaca persistida no PostgreSQL (`users` e `user_sessions`) e autorização por perfil (`owner` / `manager`) na camada HTTP de `cmd/server`, mantendo `internal/portfolio` e `/mcp` intactos e sem autenticação. O servidor troca o `http.FileServer(http.Dir("web"))` aberto por rotas explícitas (allowlist de assets públicos, rotas autenticadas e rotas exclusivas de `owner`), adiciona bootstrap idempotente do primeiro proprietário via env vars na inicialização, e inclui telas mínimas de login (`/login`) e gestão de usuários (`/users`).

## Architectural Decisions

- **Decision:** Sessões opacas em PostgreSQL (`user_sessions` com `token_hash` SHA-256) e cookie `assessor_session` (`HttpOnly`, `SameSite=Lax`, `Secure` apenas quando `r.TLS != nil`).
  - **Rationale:** Garante revogação imediata (AC-008) ao desativar, excluir, redefinir senha ou fazer logout, sobrevive a restarts do container e mantém a leitura do `role` atual via `JOIN users` a cada requisição sem dependência externa.
  - **Alternatives considered:** JWT stateless (dificulta revogação imediata sem denylist extra) e sessões em memória (perdem estado em restart).
- **Decision:** Hash de senha com `argon2id` via `golang.org/x/crypto/argon2`.
  - **Rationale:** Padrão recomendado para armazenamento de senhas, resistente a força bruta com GPU; parâmetros fixos em formato PHC (`$argon2id$v=19$m=65536,t=3,p=2$<salt_rawstd_b64>$<hash_rawstd_b64>`, com `memory=65536 KiB`, `time=3`, `threads=2`, `keyLen=32`, `saltLen=16`) e comparação em tempo constante (`crypto/subtle`).
  - **Alternatives considered:** `crypto/pbkdf2` da stdlib (descartado por preferência do usuário por `argon2id`).
- **Decision:** Proteção contra perda do último proprietário ativo usando `pg_advisory_xact_lock` nas operações de troca de perfil, desativação e exclusão (mesmo padrão de `internal/store/store.go`).
  - **Rationale:** Evita race condition entre requisições concorrentes de dois proprietários tentando rebaixar/desativar/excluir um ao outro.
  - **Alternatives considered:** Checagem simples sem lock (suscetível a corrida).
- **Decision:** Roteamento explícito no `http.ServeMux` (extraído em `newMux`) em vez de `http.FileServer(http.Dir("web"))`, com `Cache-Control: no-store` em `/api/*` e HTML protegido, e remoção do legado `web/import.html` (sem rota/redirect para `/import` ou `/import.html`).
  - **Rationale:** Fail-closed por padrão — nenhum arquivo estático ou dado vaza antes do login, e elimina superfície legada redundante; mantém `internal/portfolio` desacoplado de usuários.
  - **Alternatives considered:** Denylist sobre `FileServer` (frágil para arquivos futuros) ou manter redirect em `/import` e `/import.html` (descartado em favor da remoção do legado).
- **Decision:** Bootstrap via `BOOTSTRAP_OWNER_EMAIL`, `BOOTSTRAP_OWNER_PASSWORD` e `BOOTSTRAP_OWNER_NAME` (opcional) executado no startup sob advisory lock apenas quando `users` está vazia; migração manual em `migrations/002_users_auth.sql` seguindo a convenção do `README.md`, sem auto-migração no startup.
  - **Rationale:** Alinha com `loadDotEnv(".env")` e `migrations/` existentes sem introduzir CLI de migração nem auto-DDL no servidor.
  - **Alternatives considered:** Auto-migração em startup (descartado para preservar a convenção atual do repositório).

## Affected Areas

| Area / File | Change |
|---|---|
| `go.mod`, `go.sum` | Adicionar dependência `golang.org/x/crypto` (para `golang.org/x/crypto/argon2`) |
| `migrations/002_users_auth.sql` | Criar tabelas `users`, `user_sessions` e índice `user_sessions_user_id_idx` (aplicação manual em bancos existentes) |
| `internal/auth/password.go` | Criar helper de hash/verificação (`golang.org/x/crypto/argon2`, `crypto/subtle`, PHC `argon2id`) |
| `internal/auth/store.go` | Criar repositório PostgreSQL (bootstrap, login, sessão, CRUD de usuários, guard de último `owner` ativo) |
| `internal/auth/middleware.go` | Criar helpers `RequireAuth`, `RequireOwner`, leitura de usuário do contexto e cookie de sessão |
| `internal/auth/http.go` | Criar handlers `/api/auth/*` e `/api/users/*` |
| `cmd/server/main.go` | Executar bootstrap no startup e montar `newMux` com allowlist pública, rotas autenticadas, rotas `owner` e `/mcp` aberto (removendo redirect `GET /import`) |
| `web/import.html` | Remover arquivo legado (sem rota nem redirect para `/import` ou `/import.html`) |
| `web/login.html`, `web/login.js` | Criar tela e fluxo de login reaproveitando `style.css` e logos/tema, sem carregar `app.js` |
| `web/users.html`, `web/users.js` | Criar tela de gestão de usuários (listar, criar, trocar perfil, redefinir senha, desativar/reativar e excluir com confirmação) |
| `web/index.html`, `web/positions.html`, `web/app.js`, `web/style.css` | Ocultar `#open-import` e link `Usuários` até `/api/auth/me` confirmar `owner`; exibir perfil atual e botão `Sair`; redirecionar em `401` |
| `compose.yaml`, `.env.example`, `README.md` | Repassar env vars `BOOTSTRAP_OWNER_*` e atualizar instruções de setup, migração manual `002_users_auth.sql` e testes de integração |

## Data & Contracts

Ver delta completo de schema, DTO, matriz de acesso, endpoints e env vars em `specs/004-user-access-profiles/contracts/auth-users-api.md`.

Não há alteração em `portfolio_snapshots`, `portfolio_positions`, `historical_rates`, `internal/portfolio/*` nem nas ferramentas MCP.

## Verification Strategy

- **Unit tests:**
  - `internal/auth/password_test.go`: hash/verificação `argon2id` (formato PHC `m=65536,t=3,p=2`), salt aleatório, senha incorreta.
  - `internal/auth/http_test.go`: validação de payload, códigos HTTP (`400`/`401`/`403`/`409`) e respostas sem `password_hash`.
  - `cmd/server/auth_routes_test.go`: matriz de acesso via `newMux` (rotas públicas, `/mcp` sem auth, `302`/`401` sem sessão, `403` para `manager` em importação/`carteira.csv`/`users`, `404` em `/import` e `/import.html`, acesso liberado para `owner`).
- **Integration / E2E tests:**
  - `internal/auth/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando `assessor_test` com `001` + `002`): bootstrap idempotente (AC-002), unicidade de e-mail ativo/desativado (AC-006), bloqueio de último `owner` ativo com concorrência (AC-007), revogação imediata ao desativar/excluir/trocar senha (AC-008), reativação e reutilização de e-mail pós-exclusão (AC-009).
- **Quality checks:**
  - `go test ./...`, `go vet ./...`, `docker compose config`.
  - Integração com PostgreSQL descartável `assessor_test` aplicando `migrations/001_portfolio.sql` e `migrations/002_users_auth.sql` conforme `README.md`.

## Verify in Code

- `[VERIFY-CODE]` Conferir o trecho final de `web/style.css` (não lido por truncamento) para encaixar os novos controles da sidebar (`Usuários`, perfil atual e `Sair`) no desktop e na barra inferior mobile sem quebrar layout.
- `[VERIFY-CODE]` Conferir `cmd/server/import_test.go` e `cmd/server/import_integration_test.go` para confirmar se testam handlers diretamente ou rotas de `main.go`, garantindo compatibilidade ao extrair `newMux`.
