# Implementation Plan: Página de Recomendações

- **Spec:** `specs/005-recommendations-page/spec.md`
- **Contracts:** `specs/005-recommendations-page/contracts/recommendations-api.md`

## Summary

Adicionar o domínio isolado `internal/recommendations` (modelos/validações, repositório PostgreSQL e handlers HTTP REST) backed pelas tabelas `recommendations` e `recommendation_items` em `migrations/003_recommendations.sql`, sem novas dependências externas nem alterações em `internal/portfolio` ou `/mcp`. No `cmd/server`, registrar as rotas autenticadas (`/recommendations`, `/recommendations.js`, `/api/recommendations*`) com `requireAuth` e `protectCSRF` (liberadas para `owner` e `manager`, preservando `requireOwner` em importação e usuários). No frontend, criar `web/recommendations.html` e `web/recommendations.js` seguindo o mesmo layout de sidebar, tema e modo privacidade (`assessor-privacy` / `R$ ••••`), e adicionar o link **Recomendações** na navegação principal das páginas autenticadas.

## Architectural Decisions

- **Decision:** Novo pacote `internal/recommendations` com interface `Store` + `SQLStore` e `HTTPHandler`, injetado em `newMux`.
  - **Rationale:** Espelha exatamente o padrão de `internal/auth` (testabilidade unitária dos handlers e da matriz de acesso em `cmd/server/auth_routes_test.go` sem banco, e testes de integração isolados no repositório PostgreSQL). Mantém recomendações desacopladas de `internal/portfolio`.
  - **Alternatives considered:** Colocar lógica em `internal/store` ou `internal/portfolio` (descartado para evitar acoplar recomendações às posições importadas, conforme assumption da spec).
- **Decision:** Persistência normalizada em duas tabelas (`recommendations` e `recommendation_items`) em `migrations/003_recommendations.sql` com `CHECK` constraints espelhando as regras de negócio, `ON DELETE CASCADE` nos itens e `created_by_user_id REFERENCES users(id) ON DELETE SET NULL` + snapshot `created_by_name`.
  - **Rationale:** Garante integridade relacional e preserva autoria histórica caso um usuário seja excluído em `/users`, sem exigir soft-delete de usuários nem alterar `internal/auth`. Segue a convenção de migração manual do `README.md`.
  - **Alternatives considered:** Guardar itens em coluna `jsonb` (perde validação relacional simples por item e dificulta constraints nativas de `operation`/`target_type`/`amount_brl`).
- **Decision:** Valores monetários (`amount_brl`) trafegados como string decimal canônica (`"18500.00"` ou `null`), validados em Go com `math/big.Rat` (positivo, até 2 casas decimais) e armazenados como `numeric(18,2)`.
  - **Rationale:** Evita imprecisão de ponto flutuante e segue a mesma convenção de `internal/portfolio` (`TotalBRL`/`ValueBRL`). No frontend, o input aceita formato brasileiro (`18.500,00` ou `18500,00`), converte para decimal canônico no envio e formata com `toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' })` (ou `R$ ••••` quando `assessor-privacy === '1'`).
  - **Alternatives considered:** `float64` no JSON (risco de arredondamento) ou centavos inteiros (diverge da convenção decimal já usada no projeto).
- **Decision:** Reutilizar a lista canônica de 11 classes de ativo já adotada por `internal/csvimport/import.go` e `web/app.js` (`ações`, `FIIs`, `ETFs`, `ETFs internacionais`, `CDBs`, `títulos públicos`, `fundos`, `stocks`, `REITs`, `bonds`, `outros`).
  - **Rationale:** Atende FR-002 mantendo consistência visual e semântica com a carteira sem acoplar `internal/recommendations` ao parser CSV.
  - **Alternatives considered:** Lista reduzida ou campo texto livre (divergiria das classes reais do sistema).
- **Decision:** Página dedicada `web/recommendations.html` + `web/recommendations.js` (mesmo padrão de `web/users.html` + `web/users.js`), sem carregar `Chart.js` nem `app.js`.
  - **Rationale:** Mantém escopo enxuto, carregamento rápido e evita misturar estado de carteira/importação com o formulário dinâmico de recomendações, reaproveitando `web/style.css`, `/api/auth/me`, tema e chave `assessor-privacy`.
  - **Alternatives considered:** Estender `web/app.js` (aumentaria acoplamento em arquivo já com 433 linhas).

## Affected Areas

| Area / File | Change |
|---|---|
| `migrations/003_recommendations.sql` | Criar tabelas `recommendations`, `recommendation_items` e índices |
| `internal/recommendations/model.go` | Criar tipos de domínio, enums, lista canônica de classes e validação de criação/status/valor BRL |
| `internal/recommendations/store.go` | Criar interface `Store` e implementação PostgreSQL `SQLStore` (`List`, `Create`, `UpdateStatus`, `Delete`) |
| `internal/recommendations/http.go` | Criar `HTTPHandler` para `GET/POST /api/recommendations` e `PATCH/DELETE /api/recommendations/{id}` |
| `cmd/server/main.go` | Injetar `recommendations.NewSQLStore(db)` em `newMux` e registrar rotas autenticadas de página, JS e API com `requireAuth` e `protectCSRF` |
| `web/recommendations.html`, `web/recommendations.js` | Criar página de Recomendações (formulário dinâmico de itens, listagem cronológica, filtro por status, troca de status, exclusão com confirmação, tema, privacidade e logout) |
| `web/index.html`, `web/positions.html`, `web/users.html` | Adicionar item **Recomendações** (`/recommendations`) na navegação principal |
| `web/style.css` | Adicionar estilos mínimos para o formulário dinâmico de itens, filtros por status e cards de recomendações |
| `README.md` | Documentar aplicação manual de `migrations/003_recommendations.sql` em bancos existentes e no fluxo de `assessor_test` |

## Data & Contracts

Ver schema SQL, DTO JSON, matriz de acesso e contratos dos endpoints em `specs/005-recommendations-page/contracts/recommendations-api.md`.

Não há alteração em `internal/portfolio/*`, `internal/auth/*`, `/mcp` ou nas tabelas existentes (`portfolio_*`, `historical_rates`, `users`, `user_sessions`).

## Verification Strategy

- **Unit tests:**
  - `internal/recommendations/model_test.go`: validação de data obrigatória/inválida, lista vazia de itens, ticker vazio, classe inválida/normalização, `Comprar` + `Total` bloqueado, `Vender` com `Total` vs. valor positivo, valor zero/negativo/inválido (AC-003).
  - `internal/recommendations/http_test.go`: códigos HTTP (`200`/`201`/`204`/`400`/`404`/`413`/`415`), filtro `?status=`, status inicial `pending`, autor vindo do contexto autenticado, corpo JSON conforme contrato (AC-002, AC-003, AC-004).
  - `cmd/server/auth_routes_test.go`: ampliar matriz de acesso verificando que não autenticado recebe `302 /login` em `/recommendations` e `401` em `/recommendations.js` e `/api/recommendations*` (AC-006); `owner` e `manager` acessam todas as rotas de recomendações (AC-001, AC-004); `manager` continua recebendo `403` em importação, `carteira.csv` e `/users*` (AC-005).
- **Integration / E2E tests:**
  - `internal/recommendations/store_integration_test.go` (gated por `TEST_DATABASE_URL`, usando `assessor_test` com `001` + `002` + `003`): criação com múltiplos itens preservando ordem, listagem cronológica (`recommended_date DESC, created_at DESC`), filtro por status, atualização de status, exclusão em cascata e preservação da recomendação após exclusão do usuário autor (AC-002, AC-004).
  - Verificação manual na interface (ou via browser): cadastro com `Vender XPLG11 — Total` + `Comprar IMBB11 — R$ 18.500,00` (`FIIs`), persistência pós-reload, bloqueio de entradas inválidas, alternância do modo privacidade mascarando `R$ 18.500,00` como `R$ ••••` mantendo `Total` visível (AC-001, AC-002, AC-003, AC-004, AC-007).
- **Quality checks:**
  - `go test ./...`, `go vet ./...`, `docker compose config`.
  - Suíte de integração com `TEST_DATABASE_URL` em banco descartável `assessor_test` aplicando `001`, `002` e `003`.

## Verify in Code

- `[VERIFY-CODE]` Conferir `web/style.css` (especialmente regras de `.sidebar`, `.nav-list` em mobile e estilos de formulário/cards de `users.html`) para garantir que o 4º item de navegação (`Recomendações`) caiba corretamente no mobile e siga a linguagem visual existente.
- `[VERIFY-CODE]` Conferir se outros testes em `cmd/server/*_test.go` além de `auth_routes_test.go` invocam `newMux` diretamente ao adicionar o parâmetro `recStore`.
