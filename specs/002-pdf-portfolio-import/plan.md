# Implementation Plan: Importação de Carteira via PDF

- **Spec:** `specs/002-pdf-portfolio-import/spec.md`

## Summary

O endpoint `POST /api/import` em `cmd/server/import.go` passará a inspecionar a extensão do arquivo enviado no campo `arquivo` (`.csv` ou `.pdf`). Arquivos `.csv` seguem exatamente o caminho atual via `csvimport.Read`. Arquivos `.pdf` serão lidos em memória (sem gravação em disco), enviados de forma síncrona a um novo cliente HTTP em `internal/pdfimport` para extração estruturada via `experientiallabs.ai` no formato tabular (`[][]string`) do CSV, e validados pelas mesmas regras de `internal/csvimport` antes de alimentar a prévia e confirmação existentes.

## Architectural Decisions

- **Decision:** Extrair a validação de linhas de `internal/csvimport` para uma função compartilhada (`ValidateRows(rows [][]string) error`, que recebe `rows` incluindo `rows[0]` e normaliza `classe` in-place como já faz `csvimport.Read`) reutilizada tanto por `csvimport.Read` quanto pelo fluxo de PDF.
  - **Rationale:** Garante paridade total de obrigatoriedade, formato, normalização de `classe`, duplicidade e conflito de classificação sem duplicar lógica nem alterar o comportamento do CSV.
  - **Alternatives considered:** Converter a saída do LLM para texto CSV e chamar `csvimport.Read` (descartado por adicionar serialização/escaping desnecessário).

- **Decision:** Implementar o cliente da `experientiallabs.ai` em `internal/pdfimport` usando `net/http` da biblioteca padrão (seguindo o padrão de `internal/exchange/ptax.go`) e injetando interface/função de extração em `imports` para testes unitários sem rede.
  - **Rationale:** Evita novas dependências em `go.mod` e mantém o código simples e testável.
  - **Alternatives considered:** Adicionar SDK oficial de LLM em `go.mod` (descartado por YAGNI).

- **Decision:** Integrar com a `experientiallabs.ai` via endpoint OpenAI-compatible (`/v1/chat/completions` com arquivo PDF em base64) usando cliente `net/http` puro (sem nova dependência em `go.mod`), configurado pelas variáveis de ambiente `EXPERIENTIALLABS_API_KEY`, `EXPERIENTIALLABS_MODEL` e `EXPERIENTIALLABS_BASE_URL`.
  - **Rationale:** Confirmado pelo usuário; reutiliza a biblioteca padrão sem adicionar SDKs externos e permite configurar credencial, modelo e URL base via ambiente.
  - **Alternatives considered:** Outros formatos de payload (Responses API, Anthropic ou custom) ou adição de SDK oficial em `go.mod` (descartados após confirmação do endpoint OpenAI-compatible).

- **Decision:** Manter o limite máximo de upload atual de `5 MiB` em `POST /api/import`.
  - **Rationale:** Confirmado pelo usuário; preserva o limite de leitura em memória e o comportamento existente do endpoint para `.csv` e `.pdf`.
  - **Alternatives considered:** Aumentar o limite de upload para PDFs maiores (descartado por desnecessário e para evitar maior uso de memória).

## Affected Areas

| Area / File | Change |
|---|---|
| `internal/csvimport/import.go` | Extrair validação de `[][]string` de `Read` para função reutilizável pelo fluxo PDF |
| `internal/pdfimport/` | Criar pacote com cliente síncrono para `experientiallabs.ai` (config via env, timeout, mapeamento de JSON estruturado para `[][]string`) e testes unitários |
| `cmd/server/import.go` | Detectar extensão `.csv`/`.pdf` em `upload`, recusar outras extensões, acionar `pdfimport` para `.pdf` e reaproveitar montagem de `preview` |
| `cmd/server/main.go` | Ler configuração de ambiente da `experientiallabs.ai` e injetar extrator em `imports` |
| `compose.yaml` | Repassar variáveis de ambiente da `experientiallabs.ai` para o serviço `app` |
| `web/positions.html`, `web/import.html`, `web/app.js` | Atualizar `accept=".csv,.pdf"`, rótulos/mensagens de upload para aceitar CSV ou PDF |

## Data & Contracts

- **Endpoint existente (`POST /api/import`):** Mantém `multipart/form-data` com campo `arquivo` (1 arquivo por vez), limite máximo de upload de `5 MiB` e o mesmo JSON de resposta (`token`, `rows`, `warnings`, `errors`, `rates`, `totals`, `replacement`). Passa a aceitar `.pdf` além de `.csv`, rejeitando demais extensões com HTTP `400`:
  - Para `.csv`: mantém comportamento atual idêntico (erro em `csvimport.Read` retorna HTTP `400` com `{"error": "..."}`).
  - Para `.pdf`: após extração com `>= 1` posição, executa `csvimport.ValidateRows(rows)`. Se `ValidateRows` retornar erro, responde HTTP `200` com `{"rows": original, "errors": [err.Error()], "totals": {}, "warnings": [], "replacement": false, "token": ""}` (sem salvar `preview` em `s.pending`), permitindo que `web/app.js` renderize a prévia com o erro em `d.errors` e botão `#confirm` desabilitado (`AC-005`).
  - Falhas de PDF/provedor: configuração ausente (`EXPERIENTIALLABS_API_KEY`, `EXPERIENTIALLABS_MODEL` ou `EXPERIENTIALLABS_BASE_URL` vazios) -> HTTP `503` com `{"error": "..."}`; falha na chamada à `experientiallabs.ai` (erro de rede, status != 2xx, JSON inválido) -> HTTP `502` com `{"error": "..."}`; PDF ilegível ou sem posições identificáveis (`positions` vazio) -> HTTP `422` com `{"error": "..."}`.
- **Variáveis de ambiente:** `EXPERIENTIALLABS_API_KEY` (credencial de acesso), `EXPERIENTIALLABS_MODEL` (identificador do modelo) e `EXPERIENTIALLABS_BASE_URL` (URL base da `experientiallabs.ai`).
- **Contrato `experientiallabs.ai` (`internal/pdfimport`) e `[][]string`:**
  - Endpoint: `strings.TrimRight(EXPERIENTIALLABS_BASE_URL, "/")`: se terminar em `/v1`, concatenar `/chat/completions`; senão, `/v1/chat/completions`.
  - Headers: `Authorization: Bearer <EXPERIENTIALLABS_API_KEY>` e `Content-Type: application/json`.
  - Request JSON: `model`, `temperature: 0`, `response_format: {"type": "json_object"}`, `messages` com `system` (instruções de extração) e `user` contendo `content` array com `{"type": "file", "file": {"filename": "<nome.pdf>", "file_data": "data:application/pdf;base64,<b64>"}}` e `{"type": "text", "text": "..."}`.
  - Response JSON esperado em `choices[0].message.content`: `{"positions": [{"data_base", "instituicao", "conta", "ativo_id", "ativo", "classe", "moeda", "valor_mercado", "emissor", "pais", "quantidade", "preco_medio"}]}` (strings; se `positions` estiver vazio, retornar erro de extração).
  - Saída de `pdfimport`: `[][]string` onde `rows[0]` é o cabeçalho CSV canônico de 12 colunas (`data_base`, `instituicao`, `conta`, `ativo_id`, `ativo`, `classe`, `moeda`, `valor_mercado`, `emissor`, `pais`, `quantidade`, `preco_medio`) e `rows[1:]` são as linhas extraídas, passado diretamente para `csvimport.ValidateRows(rows [][]string) error` (que recebe `rows` incluindo `rows[0]` e normaliza `classe` in-place).

## Verification Strategy

- **Unit tests:** `internal/pdfimport` com `httptest.Server` cobrindo extração válida, PDF sem posições/ilegível, erro HTTP/timeout e configuração ausente; `cmd/server/import_test.go` cobrindo `.csv` (sem LLM), `.pdf` válido, extensão inválida e erro de validação bloqueando prévia/confirmação; `internal/csvimport/import_test.go` para regressão.
- **Integration / E2E tests:** `cmd/server/import_integration_test.go` com extrator mockado validando geração de prévia e confirmação no PostgreSQL.
- **Quality checks:** `go test ./...` e `go vet ./...`.

## Verify in Code

- `[VERIFY-CODE]` Verificar se `web/import.html` ainda é acessado diretamente ou se apenas `web/positions.html` é usado (visto que `GET /import` redireciona para `/positions#import-section`).
