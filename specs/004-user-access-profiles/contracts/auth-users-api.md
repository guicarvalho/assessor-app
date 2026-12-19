# Contract: Auth, Users & Schema (`004-user-access-profiles`)

## Database Schema (`migrations/002_users_auth.sql`)

```sql
CREATE TABLE users (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name text NOT NULL CHECK (btrim(name) <> ''),
    email text NOT NULL UNIQUE CHECK (email = lower(btrim(email)) AND email <> ''),
    password_hash text NOT NULL,
    role text NOT NULL CHECK (role IN ('owner', 'manager')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_sessions (
    token_hash text PRIMARY KEY,
    user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);

CREATE INDEX user_sessions_user_id_idx ON user_sessions (user_id);
```

- `email` é normalizado com `strings.TrimSpace(strings.ToLower(email))` antes de gravar/consultar.
- `password_hash` no formato PHC `$argon2id$v=19$m=65536,t=3,p=2$<salt_rawstd_b64>$<hash_rawstd_b64>` via `golang.org/x/crypto/argon2` (`memory=65536 KiB`, `time=3`, `threads=2`, `keyLen=32`, `saltLen=16`, `base64.RawStdEncoding`).
- `token_hash` é o SHA-256 hex do token aleatório opaco (32 bytes) armazenado no cookie `assessor_session` (`HttpOnly; SameSite=Lax; Path=/; Max-Age=604800`; `Secure` apenas quando `r.TLS != nil`).

## Shared DTO

```json
{
  "id": "uuid",
  "name": "Maria Silva",
  "email": "maria@exemplo.com",
  "role": "owner | manager",
  "active": true,
  "created_at": "2026-12-19T13:00:00Z",
  "updated_at": "2026-12-19T13:00:00Z"
}
```

Erros JSON seguem o padrão existente (`{"error": "mensagem"}`). Respostas de `/api/*` e HTML autenticado incluem `Cache-Control: no-store`.

## Access Matrix

| Rota | Sem sessão | `manager` | `owner` |
|---|---|---|---|
| `GET /mcp`, `POST /mcp`, `* /mcp` | Permitido (somente leitura) | Permitido | Permitido |
| `GET /login`, `POST /api/auth/login`, `POST /api/auth/logout` | Permitido | Permitido | Permitido |
| Assets públicos (`/style.css`, `/login.js`, `/logo-*.svg`, `/icon*`, `/manifest.webmanifest`, `/sw.js`) | Permitido | Permitido | Permitido |
| `GET /api/auth/me` | `401` | `200` | `200` |
| `GET /`, `/index.html`, `/positions`, `/positions.html`, `/app.js` | `302 /login` (`401` em `/app.js`) | `200` | `200` |
| `GET /api/portfolio`, `/api/portfolio/history`, `/api/dates` | `401` | `200` | `200` |
| `GET /import`, `GET /import.html` | `404` (removido) | `404` (removido) | `404` (removido) |
| `GET /carteira.csv` | `302 /login` | `403` | `200` |
| `POST /api/import`, `POST /api/import/{token}/confirm`, `DELETE /api/import/{token}` | `401` | `403` | Permitido |
| `GET /users`, `/users.html`, `/users.js` | `302 /login` (`401` em `/users.js`) | `403` | `200` |
| `GET/POST /api/users`, `PATCH/DELETE /api/users/{id}`, `POST /api/users/{id}/password` | `401` | `403` | Permitido |

## Auth Endpoints

- `POST /api/auth/login`
  - Body: `{"email": "...", "password": "..."}`
  - `200`: `{"user": UserDTO}` + `Set-Cookie: assessor_session=...`
  - `400`: JSON/campos inválidos
  - `401`: credenciais inválidas ou usuário inativo/excluído (mensagem genérica)
- `POST /api/auth/logout`
  - Deleta a sessão atual (se houver) e expira o cookie. Sempre `200 {"ok": true}`.
- `GET /api/auth/me`
  - `200`: `{"user": UserDTO}`
  - `401`: sessão ausente, expirada ou usuário inativo/excluído.

## Users Endpoints (`owner` only)

- `GET /api/users`
  - `200`: `{"users": [UserDTO]}` ordenado por `created_at ASC, email ASC`.
- `POST /api/users`
  - Body: `{"name": "...", "email": "...", "password": "...", "role": "owner"|"manager"}`
  - `201`: `{"user": UserDTO}`
  - `400`: `name`, `email` ou `password` vazios, ou `role` inválido
  - `409`: e-mail já cadastrado (ativo ou desativado)
- `PATCH /api/users/{id}`
  - Body: `{"role"?: "owner"|"manager", "active"?: true|false}` (ao menos um campo obrigatório)
  - `200`: `{"user": UserDTO}`
  - `400`: ID ou payload inválido
  - `404`: usuário não encontrado
  - `409`: operação deixaria zero proprietários ativos
  - Efeito colateral: quando `active` vira `false`, revoga todas as sessões de `{id}` na mesma transação.
- `POST /api/users/{id}/password`
  - Body: `{"password": "..."}`
  - `200`: `{"ok": true}`
  - `400`: ID ou senha vazia
  - `404`: usuário não encontrado
  - Efeito colateral: revoga todas as sessões de `{id}` na mesma transação.
- `DELETE /api/users/{id}`
  - `200`: `{"ok": true}`
  - `400`: ID inválido
  - `404`: usuário não encontrado
  - `409`: operação deixaria zero proprietários ativos
  - Efeito colateral: remove o registro definitivamente (`user_sessions` cai em cascata) e libera o e-mail.

## Bootstrap Env Vars

- `BOOTSTRAP_OWNER_EMAIL`: e-mail do primeiro proprietário (normalizado).
- `BOOTSTRAP_OWNER_PASSWORD`: senha inicial do primeiro proprietário.
- `BOOTSTRAP_OWNER_NAME`: nome exibido (opcional; fallback `"Proprietário"`).

Aplicado na inicialização do servidor sob `pg_advisory_xact_lock` somente quando `SELECT COUNT(*) FROM users` for `0`; se já houver usuários, o bootstrap não faz nada. Se a tabela estiver vazia e email/senha não estiverem configurados, o servidor encerra com erro explícito.
