# Implementation Plan: Armazenamento de PDFs das cartas mensais em object storage

- **Spec:** `specs/010-letters-pdf-object-storage/spec.md`

## Summary

Substituir o armazenamento binário (`bytea`) de PDFs em `manager_letter_pdfs` por armazenamento em object storage S3-compatível (Cloudflare R2 em produção e MinIO no Docker Compose local) usando `aws-sdk-go-v2/service/s3`. O PostgreSQL passa a armazenar apenas metadados e `object_key` (via nova migration `006`), enquanto o `HTTPHandler` de `internal/letters` orquestra upload, leitura para IA, limpeza best-effort e redirecionamento `302 Found` para URLs pré-assinadas válidas por 5 minutos — preservando o frontend atual sem alterações.

## Architectural Decisions

- **Decision:** Usar `github.com/aws/aws-sdk-go-v2` (`aws`, `config`, `credentials`, `service/s3`) como cliente S3-compatível, encapsulado em uma interface `ObjectStore` (`Put`, `Get`, `Delete`, `PresignGet(ctx, key, filename, ttl)`) dentro de `internal/letters`.
  - **Rationale:** É o SDK oficial recomendado pela Cloudflare R2 para Go, oferece assinatura SigV4 e `PresignGetObject` com `ResponseContentDisposition` (formatado via `mime.FormatMediaType("attachment", map[string]string{"filename": filename})` — reutilizando o padrão já adotado em `internal/letters/http.go`, compatível com RFC 6266 e nomes UTF-8/PT-BR, com fallback `attachment; filename="carta.pdf"` caso retorne vazio) e `ResponseContentType` prontos. Aceitar `ttl` em `PresignGet` (com padrão `5 * time.Minute` via `presignTTL` no `HTTPHandler`, ou quando `ttl <= 0`) permite validar expiração real em testes com TTL curto (`1–2s`) sem aguardar 5 minutos. Configurar `RequestChecksumCalculationWhenRequired` e `ResponseChecksumValidationWhenRequired` para compatibilidade garantida com Cloudflare R2 e MinIO.
  - **Alternatives considered:** `minio-go` (API menos alinhada à documentação oficial do R2) e assinatura SigV4 manual (frágil e desnecessária).

- **Decision:** Separar `SQLStore` (metadados no PostgreSQL) de `ObjectStore` (binários no S3), mantendo a orquestração no `HTTPHandler` de `internal/letters` com mecânica SQL transacional explícita no `SQLStore`.
  - **Rationale:** Mantém `SQLStore` puro e testável contra PostgreSQL sem depender de S3, e permite testar todos os cenários de falha de S3/DB em unidade com um fake em memória de `ObjectStore`. As operações transacionais garantem consistência sem vazamento de chaves:
    - `UpsertPDFMeta`: dentro de `BeginTx`, lê `SELECT object_key FROM manager_letter_pdfs WHERE letter_id = $1 FOR UPDATE` (`oldKey = ""` se `sql.ErrNoRows`), executa `INSERT ... ON CONFLICT (letter_id) DO UPDATE ...` (atualizando também `manager_letters.updated_at`), commita e retorna `(meta, oldKey, nil)`; se a carta não existir (violação de FK `23503` ou ausência em `manager_letters`), retorna `ErrNotFound`.
    - `DeletePDFMeta`: dentro de `BeginTx`, mantém a validação existente da carta (`SELECT status, global_scenario, national_scenario, portfolio_strategy FROM manager_letters WHERE id = $1 FOR UPDATE` retornando `ErrNotFound` se inexistente e `ErrInvalidInput` para carta publicada sem seções de texto), executa `DELETE FROM manager_letter_pdfs WHERE letter_id = $1 RETURNING object_key`; se `sql.ErrNoRows`, commita e retorna `("", nil)` (idempotente, preservando `204 No Content`), e se houver remoção atualiza `manager_letters.updated_at` e retorna `(objectKey, nil)`. O handler nunca chama `ObjectStore.Delete("")`.
    - `Delete` (exclusão de carta rascunho): dentro de `BeginTx`, consulta `SELECT status FROM manager_letters WHERE id = $1 FOR UPDATE` (`ErrNotFound` se inexistente; `ErrImmutable` se `published`), consulta `SELECT object_key FROM manager_letter_pdfs WHERE letter_id = $1` (`objectKey = ""` se ausente), executa `DELETE FROM manager_letters WHERE id = $1 AND status = 'draft'` (acionando `ON DELETE CASCADE`), valida `RowsAffected`, commita e retorna `(objectKey, nil)`. O handler chama `ObjectStore.Delete` somente quando `objectKey != ""`.
  - **Alternatives considered:** Acoplar o cliente S3 dentro de `SQLStore` (mistura responsabilidades e dificulta testes de integração de banco).

- **Decision:** Usar chave de objeto imutável e única por upload (`letters/<letter_id>/<uuid>.pdf`).
  - **Rationale:** Garante consistência atômica na substituição de PDF: o novo objeto é gravado antes do `UPSERT` no banco; se o banco falhar, o novo objeto é removido em best-effort sem corromper o anexo anterior; se o banco confirmar, o objeto antigo é excluído em best-effort.
  - **Alternatives considered:** Chave fixa `letters/<letter_id>.pdf` (sobrescreveria o arquivo antigo antes do commit do banco, quebrando consistência em caso de falha).

- **Decision:** Criar nova migration `migrations/006_manager_letter_pdfs_object_storage.sql` em vez de editar `005_manager_letters.sql`.
  - **Rationale:** A feature `009-monthly-manager-letter` está em PR empilhada aberta (`feat/monthly-manager-letter-impl`); adicionar `006` evita conflitos de rebase e permite aplicação incremental segura em bancos locais que já rodaram `005`, truncando `manager_letter_pdfs` conforme a premissa de substituição sem migração de histórico.
  - **Alternatives considered:** Editar `005_manager_letters.sql` in-place (quebraria bancos locais já inicializados com `005`).

- **Decision:** Responder `GET /api/letters/{id}/pdf` com `302 Found`, `Location: <presigned-url>` (TTL padrão de `5 * time.Minute`, injetável via `presignTTL` para testes) e `Cache-Control: no-store`.
  - **Rationale:** O frontend (`web/letters.html` e `web/letters.js`) já aciona o download via `<a href="/api/letters/{id}/pdf">` nativo; o navegador segue o `302` e dispara o download pelo header `Content-Disposition` formatado via `mime.FormatMediaType("attachment", map[string]string{"filename": filename})` (com fallback `attachment; filename="carta.pdf"`), compatível com RFC 6266 e nomes UTF-8/PT-BR, sem exigir mudanças no frontend nem proxy de bytes pela aplicação.
  - **Alternatives considered:** Retornar JSON `{ "url": "..." }` e abrir via JS (exigiria alterar frontend e não traz benefício).

- **Decision:** Suportar `S3_PUBLIC_ENDPOINT` opcional (além de `S3_ENDPOINT`) para geração de URLs pré-assinadas.
  - **Rationale:** No Docker Compose local, o container `app` alcança o storage via rede interna (`http://storage:9000`), mas o navegador no host precisa acessar `http://127.0.0.1:9000`. Como o header `Host` integra a assinatura SigV4, o presigner deve assinar diretamente contra `S3_PUBLIC_ENDPOINT` quando configurado (em produção R2, omite-se e ambos usam `S3_ENDPOINT`).
  - **Alternatives considered:** Reescrever o host da URL após assinar (invalida a assinatura SigV4).

- **Decision:** Usar MinIO (`quay.io/minio/minio:RELEASE.2025-04-22T22-12-26Z`) + container one-shot de inicialização (`quay.io/minio/mc:RELEASE.2025-04-16T18-13-26Z`) no `compose.yaml` com bucket privado pré-criado (`assessor-letters`), expondo apenas em loopback (`127.0.0.1:9000:9000`) para casar com `S3_PUBLIC_ENDPOINT=http://127.0.0.1:9000`.
  - **Rationale:** Leve, S3-compatível completo (SigV4, bucket privado por padrão, `response-content-disposition`), healthcheck explícito (`mc ready local` ou endpoint `/minio/health/live`) e zero passos manuais via `storage-init` (`depends_on: storage: condition: service_healthy`) executando `mc alias set local http://storage:9000 "$S3_ACCESS_KEY_ID" "$S3_SECRET_ACCESS_KEY" && mc mb --ignore-existing "local/$S3_BUCKET" && mc anonymous set none "local/$S3_BUCKET"` antes do `app` (`depends_on: storage-init: condition: service_completed_successfully`). Preferir imagens `quay.io/minio/minio` + `quay.io/minio/mc` (ou tag explícita verificável `minio/minio:RELEASE.2025-04-22T22-12-26Z`); caso o projeto MinIO restrinja imagens/tags nos registries, adotar fallback explícito para `rustfs/rustfs`.
  - **Alternatives considered:** LocalStack (pesado para uso apenas de S3) e Garage (setup multi-etapa mais verboso em Compose).

- **Decision:** Tratamento explícito de falhas de object storage: falhas em upload de novo arquivo (`PutPDF`), geração de link temporário (`GetPDF`) ou leitura para extração via IA (`ExtractPDFByID`) retornam `502 Bad Gateway` com mensagem JSON padrão clara sem gravar binário nem metadados inconsistentes; em remoção de anexo (`DeletePDF`), substituição de PDF (objeto anterior em `PutPDF`), exclusão de rascunho (`Delete`) ou rollback após erro de DB, após persistir/remover no banco a exclusão do objeto no storage é **best-effort** com registro do erro em log padrão/estruturado, sem bloquear o fluxo concluído do usuário.
  - **Rationale:** Alinha consistência forte de metadados (nunca apontar para objeto inexistente) com a regra de não bloquear o fluxo do gestor em falhas de limpeza de objetos órfãos.

## Affected Areas

| Area / File | Change |
|---|---|
| `go.mod`, `go.sum` | Adicionar `github.com/aws/aws-sdk-go-v2` (`aws`, `config`, `credentials`, `service/s3`). |
| `migrations/006_manager_letter_pdfs_object_storage.sql` | Criar migration: truncar `manager_letter_pdfs`, remover coluna `data` e adicionar `object_key text NOT NULL UNIQUE CHECK (btrim(object_key) <> '')`. |
| `internal/letters/objectstore.go` | Criar interface `ObjectStore`, config/validação de env (`S3_*`) e implementação `S3ObjectStore` (`Put`, `Get`, `Delete`, `PresignGet(ctx, key, filename, ttl)` com TTL padrão de `5 * time.Minute` e `ResponseContentDisposition` via `mime.FormatMediaType`). |
| `internal/letters/objectstore_test.go` | Criar testes unitários de validação de config, geração de `object_key`, URLs pré-assinadas (incluindo nome UTF-8/PT-BR) e integração opcional com storage local (incluindo expiração com TTL curto). |
| `internal/letters/model.go` | Substituir `LetterPDFData` por `LetterPDFMeta` (sem campo `Data []byte`, com `ObjectKey string`). |
| `internal/letters/store.go` | Adaptar `Store` e `SQLStore` para persistir apenas metadados + `object_key` com transações explícitas em `UpsertPDFMeta`, `DeletePDFMeta` (`RETURNING object_key`) e `Delete` (retornando `object_key` do anexo removido em cascata). |
| `internal/letters/http.go` | Injetar `ObjectStore` e `presignTTL` (padrão `5 * time.Minute`) em `HTTPHandler`; atualizar `PutPDF`, `GetPDF` (`302 Found`), `DeletePDF`, `Delete` e `ExtractPDFByID` com pré-checagens, orquestração S3, `502` padronizado e limpeza best-effort com log. |
| `internal/letters/store_integration_test.go`, `internal/letters/http_test.go` | Atualizar testes para novo schema/interface e cobrir todos os ACs (upload, substituição, redirect 302, negação de rascunho ao owner, extração IA via S3, falhas de S3 e limpeza best-effort). |
| `cmd/server/main.go`, `cmd/server/auth_routes_test.go` | Inicializar `S3ObjectStore` no startup falhando explicitamente se config ausente/inválida; injetar no `newMux`; ajustar stubs/testes de rota de `GET /api/letters/{id}/pdf`. |
| `compose.yaml`, `.env.example`, `README.md` | Adicionar serviços `storage` (MinIO) e `storage-init` (criação idempotente do bucket privado) + volume `storage_data` + envs `S3_*` no `app`; documentar envs para R2/local e migration `006`. |

## Data & Contracts

Detalhes completos em `specs/010-letters-pdf-object-storage/contracts/letters-pdf-storage.md`. Resumo do delta:

- **Schema (`migrations/006_manager_letter_pdfs_object_storage.sql`):** remove `data bytea` e adiciona `object_key text NOT NULL UNIQUE CHECK (btrim(object_key) <> '')` em `manager_letter_pdfs`.
- **Variáveis de ambiente obrigatórias no startup:** `S3_ENDPOINT`, `S3_BUCKET`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`. Opcionais: `S3_REGION` (padrão `auto`), `S3_PUBLIC_ENDPOINT` (padrão igual a `S3_ENDPOINT`), `S3_USE_PATH_STYLE` (padrão `true`).
- **Endpoint alterado:** `GET /api/letters/{id}/pdf` passa de `200 OK` (binário) para `302 Found` com `Location: <presigned-url>` (TTL padrão de `5 * time.Minute`, injetável em testes; `response-content-disposition` via `mime.FormatMediaType("attachment", map[string]string{"filename": filename})` com fallback `attachment; filename="carta.pdf"`; `response-content-type=application/pdf`) e `Cache-Control: no-store`. Demais endpoints `/api/letters*` mantêm o mesmo contrato JSON.

## Verification Strategy

- **Unit tests:**
  - Validação de configuração de ambiente (`S3_*` ausente, URL inválida, fallback de `S3_PUBLIC_ENDPOINT` e `S3_REGION`).
  - `HTTPHandler` com fake `ObjectStore`: upload grava no storage e salva metadados sem binário; substituição apaga objeto antigo; falha de DB no upload faz limpeza do novo objeto; `GET /api/letters/{id}/pdf` retorna `302` para gestor (rascunho/publicada) e proprietário (publicada) e `404` sem chamar `PresignGet` para proprietário em rascunho; `ExtractPDFByID` lê do `ObjectStore`; indisponibilidade do `ObjectStore` retorna `502` sem corromper DB; erro na limpeza de objeto antigo/removido é apenas logado sem falhar o request.
  - `cmd/server/auth_routes_test.go`: validar proteção de rotas e `302` em `GET /api/letters/{id}/pdf`.
- **Integration / E2E tests:**
  - `internal/letters/store_integration_test.go` contra `assessor_test` com `migrations/001`..`006` aplicadas.
  - Smoke test via `docker compose up -d`: verificar criação automática do bucket privado, upload/substituição/download via `302`, bloqueio de acesso direto sem assinatura (403 no MinIO) e exclusão do objeto no bucket.
- **Quality checks:**
  - `go test ./...`
  - `go vet ./...`
  - `docker compose config`

## Verify in Code

- `[VERIFY-CODE]` Confirmar no ambiente de execução o pull/execução das imagens explícitas `quay.io/minio/minio:RELEASE.2025-04-22T22-12-26Z` e `quay.io/minio/mc:RELEASE.2025-04-16T18-13-26Z` (ou `minio/minio:RELEASE.2025-04-22T22-12-26Z`, com fallback explícito para `rustfs/rustfs` caso haja restrição de imagem/tag) e o healthcheck (`/minio/health/live` ou `mc ready local`) no `docker compose up`.
