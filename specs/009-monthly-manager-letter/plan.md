# Implementation Plan: Carta mensal do gestor

- **Spec:** `specs/009-monthly-manager-letter/spec.md`

## Summary

Implementar o módulo de **Cartas mensais** com novo pacote `internal/letters` (persistência PostgreSQL, sanitização HTML por allowlist, validação de ciclo de vida e extrator PDF via IA reutilizando o provedor `EXPERIENTIALLABS_*`), middleware `auth.RequireManager`, rotas REST em `cmd/server/main.go` e nova tela estática `web/letters.html` + `web/letters.js` (lista, leitura e editor rico em JS puro), além do destaque discreto por competência na **Visão geral** (`web/index.html` + `web/app.js`). Todo o fluxo respeita a fronteira de confiança da spec (gestor escreve; proprietário somente leitura em cartas publicadas) sem novas dependências externas nem infraestrutura adicional.

## Architectural Decisions

- **Decision:** Armazenar o anexo PDF (máx. 15 MB, 1 por carta) em tabela dedicada `manager_letter_pdfs` (`BYTEA`) no PostgreSQL, separada de `manager_letters`.
  - **Rationale:** Em produção (`compose.prod.yaml`), o container `app` é stateless e apenas o PostgreSQL possui volume persistente. Separar o binário em tabela própria evita carregar `BYTEA` nas listagens/leituras, garante limpeza transacional (`ON DELETE CASCADE` ao excluir rascunho) e comporta o volume esperado (~12 cartas/ano) sem adicionar S3 ou volumes de disco.
  - **Alternatives considered:** Disco local (exigiria novo volume em `compose.prod.yaml` e cuidado com backup/consistência transacional); object storage externo (complexidade e dependência fora do escopo YAGNI).

- **Decision:** Implementar o editor de texto rico em JavaScript vanilla (`contenteditable="true"` + barra de formatação acessível com ícones Lucide) alinhado ao componente `.rich-editor` do Doop, com sanitização HTML por allowlist no backend usando `golang.org/x/net/html` (já presente em `go.mod`).
  - **Rationale:** O frontend `web/` não possui bundler nem dependências npm em runtime; um componente enxuto cobre exatamente negrito (`<strong>`), itálico (`<em>`), listas (`<ul>`, `<ol>`, `<li>`) e citações (`<blockquote>`) com fidelidade entre editor, pré-visualização e leitura. A sanitização no servidor normaliza marcação colada de fontes externas e impede HTML malformado ou atributos indevidos sem adicionar dependências.
  - **Alternatives considered:** Bibliotecas externas como TipTap/Quill (introduziriam build/vendor pesado desnecessário para 4 formatações); Markdown bruto (diverge do protótipo oficial do Doop que define editor visual rico).

- **Decision:** Reutilizar a integração OpenAI-compatible existente (`EXPERIENTIALLABS_BASE_URL`, `EXPERIENTIALLABS_API_KEY`, `EXPERIENTIALLABS_MODEL`) para extração de PDF com IA, expondo `POST /api/letters/extract-pdf` (upload multipart para carta ainda não salva) e `POST /api/letters/{id}/extract-pdf` (PDF já salvo na carta).
  - **Rationale:** Evita novas variáveis de ambiente ou SDKs, reaproveita o mapeamento de erros já consolidado em `internal/pdfimport` (503 configuração ausente, 422 PDF ilegível, 502 falha upstream) e permite acionar a extração antes ou depois de salvar o rascunho.
  - **Alternatives considered:** Exigir salvar rascunho antes de extrair (atrito desnecessário no fluxo do editor); novo provedor de IA (fora do padrão do repo).

- **Decision:** Adicionar middleware `auth.RequireManager` em `internal/auth/middleware.go` e controlar visibilidade/leitura por perfil diretamente nos handlers de `internal/letters`, sem cache em memória (`CachedStore`).
  - **Rationale:** Espelha `auth.RequireOwner` para bloquear rotas de escrita/gestão ao proprietário (403). Nas rotas de leitura, o proprietário recebe 404 para rascunhos e dispara atualização atômica `COALESCE(owner_read_at, now())` na primeira abertura de carta publicada. Sem cache em memória, o indicador *"Nova"* reflete a leitura imediatamente e o volume de dados (~12 registros/ano) não justifica invalidação adicional.
  - **Alternatives considered:** Reaproveitar `CachedStore` (adicionaria risco de badge desatualizado por perfil sem ganho relevante).

## Affected Areas

| Area / File | Change |
|---|---|
| `migrations/005_manager_letters.sql` | Criar tabelas `manager_letters` (com `UNIQUE (competence)` e checks de estado) e `manager_letter_pdfs` (`BYTEA`, `ON DELETE CASCADE`, limite 15 MB). |
| `internal/auth/middleware.go` | Adicionar `RequireManager(next http.Handler)` retornando 403 para perfis diferentes de `manager`. |
| `internal/letters/model.go` | Definir tipos, validações de competência (`AAAA-MM`), ciclo de vida (`draft` → `published`, irreversível), validação de publicação e erros de domínio (`ErrNotFound`, `ErrConflict`, `ErrInvalidInput`, `ErrImmutable`). |
| `internal/letters/sanitize.go` | Sanitizador HTML por allowlist (`p`, `br`, `strong`, `em`, `ul`, `ol`, `li`, `blockquote`) via `golang.org/x/net/html` + helper de texto plano para checar campos vazios e gerar resumo de card. |
| `internal/letters/store.go` | Implementar `Store` e `SQLStore` (listagem filtrada por ano/situação/perfil + contadores KPI, busca por ID e por competência, marcação atômica `MarkOwnerRead`, CRUD, upload/download/remoção transacional de PDF). |
| `internal/letters/extractor.go` | Cliente de extração de carta em PDF via `EXPERIENTIALLABS_*` retornando JSON estruturado (`title`, `executive_summary`, `global_scenario`, `national_scenario`, `portfolio_strategy`) já sanitizado. |
| `internal/letters/http.go` | Handlers REST para lista, detalhe, lookup por competência, criação, atualização/publicação, exclusão de rascunho, PDF (PUT/GET/DELETE) e extração IA. |
| `cmd/server/main.go` | Registrar rotas HTML (`/letters`, `/letters.js`) e endpoints `/api/letters*` com `requireAuth`, `requireManager` e `protectCSRF`. |
| `web/letters.html`, `web/letters.js` | Criar tela **Cartas mensais** (lista + KPIs + destaque não lida, leitura editorial com suporte ao deep-link `/letters?id=<uuid>`, editor do gestor com zona de upload PDF, bloco `.ai-extract` em 5 estados — sem PDF/desabilitado, PDF anexado/pronto para extrair, extraindo/loading, preenchido com sucesso, erro preservando PDF e texto —, editor rico, pré-visualização em `<dialog>`, confirmações via `window.assessorConfirm` e coreografia de publicação com PDF local). |
| `web/index.html`, `web/app.js` | Exibir destaque discreto *"Ler carta de \<Mês Ano\>"* (com selo *"Nova"* enquanto `owner_read_at == null`) conforme competência selecionada na **Visão geral**, com deep-link direto `/letters?id=<uuid>`. |
| `web/sidebar.js`, `web/{index,positions,recommendations,movements,income,users}.html` | Incluir item **Cartas mensais** (`/letters`) na navegação desktop e no menu *Mais* mobile. |
| `web/style.css`, `web/mobile.css` | Adicionar estilos flat com tokens semânticos (`web/tokens.css`) para `.letter-card`, `.rich-editor`, `.ai-extract`, `.letter-article` e banner da Visão geral (claro, escuro, privacidade e responsivo). |
| `web/lucide-0.468.0-subset.min.js` | Sincronizar novos ícones Lucide via `node scripts/sync-icons.mjs`. |
| `go.mod` | Promover `golang.org/x/net` (já presente como indireto) para dependência direta via `go mod tidy` ao importar `golang.org/x/net/html`. |

## Data & Contracts

Ver contratos detalhados de schema SQL e endpoints REST em [contracts/letters-api.md](contracts/letters-api.md).

Resumo do delta:
- **PostgreSQL (`migrations/005_manager_letters.sql`):**
  - `manager_letters`: `id`, `competence` (`UNIQUE`, `AAAA-MM`), `title`, `executive_summary`, `global_scenario`, `national_scenario`, `portfolio_strategy`, `status` (`draft`|`published`), `author_user_id`, `author_name`, `published_at`, `owner_read_at`, `created_at`, `updated_at`.
  - `manager_letter_pdfs`: `letter_id` (`PK/FK CASCADE`), `filename`, `content_type`, `size_bytes` (`<= 15728640`), `data` (`BYTEA`), `uploaded_at`.
- **REST (`/api/letters*`):**
  - Leitura (`requireAuth`, filtrada por perfil): `GET /api/letters`, `GET /api/letters/by-competence/{competence}`, `GET /api/letters/{id}`, `GET /api/letters/{id}/pdf`.
  - Gestão (`requireManager` + `protectCSRF`): `POST /api/letters`, `PUT /api/letters/{id}`, `DELETE /api/letters/{id}`, `PUT /api/letters/{id}/pdf`, `DELETE /api/letters/{id}/pdf`, `POST /api/letters/extract-pdf`, `POST /api/letters/{id}/extract-pdf` (retorna `404` se a carta não existir ou não tiver PDF anexado).
  - Autoria em `POST /api/letters`: `author_user_id` deriva de `auth.User.ID` e `author_name` (`NOT NULL`) deriva de `auth.User.Name` (com fallback para `auth.User.Email` se vazio após trim).
  - Coreografia de publicação de carta nova com PDF local (inclusive apenas resumo + PDF, sem seções de texto): o editor cria primeiro como `draft` (`POST /api/letters`), faz upload do PDF (`PUT /api/letters/{id}/pdf`) e então publica (`PUT /api/letters/{id}` com `status: "published"`); se algum passo falhar após a criação do rascunho, o editor mantém o `id` recém-criado em estado para que nova tentativa atualize a mesma carta em vez de causar `409 Conflict`.

## Verification Strategy

- **Unit tests:**
  - `internal/letters/model_test.go` e `sanitize_test.go`: validação de competência, regras de obrigatoriedade (rascunho vs. publicação), irreversibilidade de publicação, remoção de PDF que invalidaria carta publicada, sanitização HTML (preservação de `strong`/`em`/`ul`/`ol`/`li`/`blockquote` e remoção de scripts/estilos).
  - `internal/letters/extractor_test.go`: mock HTTP simulando sucesso, configuração ausente (503), PDF ilegível (422) e falha upstream (502).
  - `internal/letters/http_test.go` e `cmd/server/auth_routes_test.go`: segregação `manager` vs. `owner` (403 em mutações, 404 em rascunhos para `owner`), conflito 409 de competência duplicada, validação de PDF (extensão, magic bytes `%PDF-`, >15 MB), confirmação automática de leitura idempotente (`owner` marca na 1ª abertura e preserva timestamp; `manager` não marca).
- **Integration tests:**
  - `internal/letters/store_integration_test.go`: ciclo completo em PostgreSQL (criar rascunho, conflito de competência, upload/substituição/remoção de PDF, publicar, editar publicada, rejeitar exclusão de publicada, `MarkOwnerRead` idempotente, `ON DELETE CASCADE` ao excluir rascunho).
- **Quality checks:**
  - `go test ./...` e `go vet ./...`
  - `docker compose config`
  - `node scripts/sync-icons.mjs --check`
  - Auditoria de UI/UX contra `DESIGN.md` e `detect.mjs` do Impeccable nas telas alteradas em `web/`.
