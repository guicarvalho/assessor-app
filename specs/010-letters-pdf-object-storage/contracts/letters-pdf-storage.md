# Contracts: Armazenamento de PDFs das cartas mensais em object storage

Delta sobre `specs/009-monthly-manager-letter/contracts/letters-api.md`.

## Database Schema Delta (`migrations/006_manager_letter_pdfs_object_storage.sql`)

```sql
TRUNCATE TABLE manager_letter_pdfs;

ALTER TABLE manager_letter_pdfs
    DROP COLUMN data,
    ADD COLUMN object_key text NOT NULL UNIQUE CHECK (btrim(object_key) <> '');
```

- Formato da chave: `letters/<letter_id>/<uuid>.pdf` (imutável por upload).
- Nenhum conteúdo binário é persistido no PostgreSQL.

## Environment Variables (`S3_*`)

| Variável | Obrigatória | Padrão | Descrição |
|---|---|---|---|
| `S3_ENDPOINT` | Sim | — | URL do endpoint S3-compatível usada pelo backend (ex.: `https://<account_id>.r2.cloudflarestorage.com` em produção R2; `http://storage:9000` no Compose). |
| `S3_BUCKET` | Sim | — | Nome do bucket privado (ex.: `assessor-letters`). |
| `S3_ACCESS_KEY_ID` | Sim | — | Access Key ID do bucket. |
| `S3_SECRET_ACCESS_KEY` | Sim | — | Secret Access Key do bucket. |
| `S3_REGION` | Não | `auto` | Região S3 (`auto` para Cloudflare R2; aceita qualquer região no MinIO). |
| `S3_PUBLIC_ENDPOINT` | Não | `S3_ENDPOINT` | URL base usada na assinatura de links pré-assinados enviados ao navegador (ex.: `http://127.0.0.1:9000` no Compose; omitir em produção R2). |
| `S3_USE_PATH_STYLE` | Não | `true` | Endereçamento path-style (`<endpoint>/<bucket>/<key>`). |

Se qualquer variável obrigatória estiver ausente ou qualquer URL/booleano for inválido, o servidor falha explicitamente na inicialização (`log.Fatal`), sem fallback.

## HTTP Endpoint Delta

### `GET /api/letters/{id}/pdf`

- **Autenticação/Permissão:** inalterada (`requireAuth`; `manager` acessa rascunhos e publicadas; `owner` acessa apenas publicadas, recebendo `404 Not Found` para rascunhos sem emissão de link).
- **Resposta `302 Found`:**
  - `Location`: URL pré-assinada do object storage com validade padrão de **5 minutos** (`5 * time.Minute`, injetável em testes via parâmetro `ttl` em `PresignGet(ctx, key, filename, ttl)` / campo `presignTTL` do handler para testar expiração real com TTL curto), assinada com:
    - `response-content-disposition`: formatado via `mime.FormatMediaType("attachment", map[string]string{"filename": filename})` (reutilizando o padrão de `internal/letters/http.go`, compatível com RFC 6266 e nomes UTF-8/PT-BR, com fallback `attachment; filename="carta.pdf"` caso retorne vazio)
    - `response-content-type=application/pdf`
  - `Cache-Control: no-store`
- **Erros:**
  - `404 Not Found`: carta inexistente, rascunho solicitado por `owner` ou carta sem PDF anexado.
  - `502 Bad Gateway`: falha ao gerar link temporário no object storage (`{ "error": "serviço de armazenamento de PDFs indisponível" }`).

### Pré-checagens e Erros de Object Storage nos demais endpoints

- **Pré-checagens antes de chamar `ObjectStore`:**
  - `PUT /api/letters/{id}/pdf`: verificar existência da carta (`404 Not Found`) antes de invocar `ObjectStore.Put`, evitando upload órfão para carta inexistente.
  - `POST /api/letters/{id}/extract-pdf`: verificar `extractor != nil` (`503 Service Unavailable`) antes de invocar `ObjectStore.Get`.
- **Falhas de Object Storage em leitura/escrita (`502 Bad Gateway`):**
  - `PUT /api/letters/{id}/pdf`, `GET /api/letters/{id}/pdf` e `POST /api/letters/{id}/extract-pdf` retornam `502 Bad Gateway` com payload JSON padrão consistente `{ "error": "serviço de armazenamento de PDFs indisponível" }`, sem persistir binário nem metadados inconsistentes no banco.
- **Limpeza best-effort após persistência/remoção no banco:**
  - `PUT /api/letters/{id}/pdf` (objeto anterior em substituição), `DELETE /api/letters/{id}/pdf` e `DELETE /api/letters/{id}` (rascunho): após commit no banco, a exclusão do objeto no storage ocorre apenas quando `object_key != ""` e em modo **best-effort**; eventuais falhas são registradas em log padrão/estruturado sem bloquear o fluxo concluído do usuário (`200`/`204`).
