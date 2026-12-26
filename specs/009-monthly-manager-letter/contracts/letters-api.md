# Contracts: Carta mensal do gestor (`/api/letters`)

## Database Schema (`migrations/005_manager_letters.sql`)

```sql
CREATE TABLE manager_letters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    competence text NOT NULL UNIQUE CHECK (competence ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    title text NOT NULL CHECK (btrim(title) <> ''),
    executive_summary text NOT NULL DEFAULT '',
    global_scenario text NOT NULL DEFAULT '',
    national_scenario text NOT NULL DEFAULT '',
    portfolio_strategy text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    author_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    author_name text NOT NULL CHECK (btrim(author_name) <> ''),
    published_at timestamptz,
    owner_read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (status = 'draft' AND published_at IS NULL AND owner_read_at IS NULL)
        OR (status = 'published' AND published_at IS NOT NULL)
    )
);

CREATE TABLE manager_letter_pdfs (
    letter_id uuid PRIMARY KEY REFERENCES manager_letters(id) ON DELETE CASCADE,
    filename text NOT NULL CHECK (btrim(filename) <> ''),
    content_type text NOT NULL DEFAULT 'application/pdf' CHECK (content_type = 'application/pdf'),
    size_bytes integer NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 15728640),
    data bytea NOT NULL,
    uploaded_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX manager_letters_status_comp_idx ON manager_letters (status, competence DESC);
```

## REST Endpoints

Todos os endpoints exigem sessão autenticada (`requireAuth`) e retornam `Cache-Control: no-store`. Endpoints de escrita exigem `requireManager` (`403` para `owner`) e proteção CSRF (`protectCSRF`).

### DTOs

- **LetterSummary** (usado na listagem):
  ```json
  {
    "id": "uuid",
    "competence": "2026-12",
    "title": "string",
    "executive_summary": "<p>...</p>",
    "executive_summary_text": "string",
    "status": "draft | published",
    "author_name": "string",
    "published_at": "2026-12-24T12:00:00Z | null",
    "owner_read_at": "2026-12-25T09:00:00Z | null",
    "has_pdf": true,
    "pdf_filename": "carta-dezembro-2026.pdf | null",
    "pdf_size_bytes": 1245678,
    "updated_at": "2026-12-24T12:00:00Z"
  }
  ```
- **LetterDetail** (estende `LetterSummary` com seções completas):
  - `global_scenario`, `national_scenario`, `portfolio_strategy` (HTML sanitizado)
  - `pdf`: `{ "filename": "string", "size_bytes": 12345, "uploaded_at": "RFC3339" } | null`

### Endpoints de Leitura (`owner` e `manager`)

1. **`GET /api/letters?year=2026&status=all|unread|read|draft`**
   - Query params opcionais:
     - `year` (`YYYY`): opcional; se omitido, lista cartas de todos os anos. `summary.year` e `summary.published_in_year` usam o `year` informado ou o ano corrente quando `year` é omitido. `available_years` lista os anos distintos com cartas visíveis ao perfil (ordenados de forma decrescente).
     - `status` (`all` | `unread` | `read` | `draft`): opcional, padrão `all`. Para `owner`, rascunhos são sempre excluídos (se `status=draft`, retorna `letters: []`) e `summary.draft_count` é omitido.
   - `summary` (`unread_count`, `draft_count`, `latest_published_at`, `latest_unread_competence`) e `highlighted_unread` são globais (independentes dos filtros `year`/`status`); `highlighted_unread` é `null` quando não houver carta publicada não lida.
   - Resposta `200`:
     ```json
     {
       "letters": [/* LetterSummary ordenado por competence DESC */],
       "highlighted_unread": {/* LetterSummary mais recente publicada com owner_read_at == null */} | null,
       "summary": {
         "year": 2026,
         "published_in_year": 12,
         "latest_published_at": "2026-12-24T12:00:00Z | null",
         "unread_count": 1,
         "latest_unread_competence": "2026-12 | null",
         "draft_count": 1
       },
       "available_years": [2027, 2026]
     }
     ```
2. **`GET /api/letters/by-competence/{competence}`**
   - Retorna apenas carta `published` para `AAAA-MM` (nunca rascunho; não marca leitura).
   - Resposta `200`: `{ "letter": { "id", "competence", "title", "published_at", "owner_read_at" } | null }`.
3. **`GET /api/letters/{id}`**
   - Para `owner`: retorna `404` se a carta for `draft`. Se `published` e `owner_read_at IS NULL`, grava `owner_read_at = COALESCE(owner_read_at, now())` antes de responder.
   - Para `manager`: retorna `draft` ou `published` sem alterar `owner_read_at`.
   - Resposta `200`: `{ "letter": LetterDetail }`.
4. **`GET /api/letters/{id}/pdf`**
   - Para `owner`: `404` se rascunho ou sem PDF.
   - Resposta `200`: `Content-Type: application/pdf`, `Content-Disposition: attachment; filename="..."`, `X-Content-Type-Options: nosniff`.

### Endpoints do Gestor (`manager` + CSRF)

5. **`POST /api/letters`** (`application/json`)
   - Body: `{ "competence", "title", "executive_summary", "global_scenario", "national_scenario", "portfolio_strategy", "status": "draft" | "published" }`
   - Autoria: `author_user_id` deriva de `auth.User.ID` e `author_name` (`NOT NULL`) deriva de `auth.User.Name` (com fallback para `auth.User.Email` caso vazio após trim).
   - Validações: `competence` (`AAAA-MM`) e `title` obrigatórios; se `status == "published"`, exige também `executive_summary` não vazio e ao menos uma seção preenchida (PDF ainda não anexado na criação).
   - Coreografia do editor ao clicar em **Publicar** numa carta nova com PDF local anexado (inclusive sem seções de texto preenchidas, apenas resumo + PDF): o frontend cria primeiro como `draft` (`POST /api/letters`), faz upload do PDF (`PUT /api/letters/{id}/pdf`) e então publica (`PUT /api/letters/{id}` com `status: "published"`). Se algum passo falhar após a criação do rascunho, o editor mantém o `id` recém-criado em estado para que nova tentativa atualize a mesma carta em vez de causar `409 Conflict`.
   - Conflito de competência existente: `409 Conflict` com `{ "error": "...", "existing_id": "uuid", "competence": "AAAA-MM" }`.
   - Resposta `201`: `{ "letter": LetterDetail }`.
6. **`PUT /api/letters/{id}`** (`application/json`)
   - Atualiza campos — incluindo `competence`, que é editável tanto em `draft` quanto em `published` — e permite transição `draft -> published`.
   - Se `competence` colidir com outra carta existente, retorna `409 Conflict` com `{ "error": "...", "existing_id": "uuid", "competence": "AAAA-MM" }`.
   - Se a carta já estiver `published` e o body pedir `status: "draft"`, retorna `409 Conflict`.
   - Se o estado resultante for `published`, exige `competence`, `title`, `executive_summary` e (ao menos 1 seção não vazia OU PDF anexado).
   - Resposta `200`: `{ "letter": LetterDetail }`.
7. **`DELETE /api/letters/{id}`**
   - Exclui apenas quando `status == "draft"` (`204 No Content`).
   - Se `status == "published"`, retorna `409 Conflict`.
8. **`PUT /api/letters/{id}/pdf`** (`multipart/form-data`, campo `file`)
   - Aceita apenas `.pdf` com assinatura `%PDF-` e tamanho `<= 15 MiB` (`15728640` bytes); rejeita com `400` ou `413`.
   - Insere ou substitui o PDF em `manager_letter_pdfs`.
   - Resposta `200`: `{ "pdf": { "filename", "size_bytes", "uploaded_at" } }`.
9. **`DELETE /api/letters/{id}/pdf`**
   - Se a carta estiver `published` e todas as 3 seções de texto estiverem vazias, rejeita com `400 Bad Request` (carta publicada ficaria inválida).
   - Resposta `204 No Content`.
10. **`POST /api/letters/extract-pdf`** (`multipart/form-data`, campo `file`) e **`POST /api/letters/{id}/extract-pdf`**
    - Valida PDF (máx. 15 MB, `%PDF-`), envia ao provedor `EXPERIENTIALLABS_*`, sanitiza o HTML extraído e retorna `200`:
      ```json
      {
        "extracted": {
          "title": "string",
          "executive_summary": "<p>...</p>",
          "global_scenario": "<p>...</p>",
          "national_scenario": "<p>...</p>",
          "portfolio_strategy": "<p>...</p>"
        }
      }
      ```
    - Erros: `404 Not Found` (em `POST /api/letters/{id}/extract-pdf` quando a carta não existir ou não possuir PDF anexado), `503` (IA não configurada), `422` (PDF ilegível/sem conteúdo extraível), `502` (falha upstream). Nunca altera nem publica a carta no banco.
