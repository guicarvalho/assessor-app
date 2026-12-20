# Implementation Plan: Histórico de proventos recebidos

- **Spec:** `specs/007-income-history/spec.md`

## Summary

Criar página autenticada que consulta a API de movimentações existente com `type=income` e filtros de data e ativo. Filtrar o subtipo no cliente e usar o mesmo conjunto para tabela e gráfico mensal. Reutilizar o padrão visual, navegação e Chart.js existentes, mantendo o modo de privacidade.

## Architectural Decisions

- **Decision:** Reutilizar `GET /api/movements` sem alterar seu contrato ou a importação; filtrar `movement_type` no navegador.
  - **Rationale:** A API já retorna os registros completos e os três subtipos, sem paginação.
  - **Alternatives considered:** Novo endpoint ou filtro no servidor acrescentaria contrato sem necessidade para esta entrega.
- **Decision:** Agregar valores decimais de `operation_value` exatamente, usando aritmética inteira escalada antes da apresentação do gráfico; ordenar meses cronologicamente e exibir somente meses com registros.
  - **Rationale:** Evita divergências por ponto flutuante e mantém tabela e gráfico no mesmo recorte.
  - **Alternatives considered:** Somar valores diretamente como `Number` pode produzir erros monetários.

## Affected Areas

| Area / File | Change |
|---|---|
| `cmd/server/main.go` | Registrar página e script sob `requireAuth`, como movimentações. |
| `cmd/server/main_test.go` | Cobrir rotas autenticadas e permissões existentes. |
| `web/income.html`, `web/income.js` | Página, filtros, histórico, gráfico e estados de carregamento, vazio e erro. |
| `web/*.html` | Acrescentar navegação para proventos nas páginas existentes. |
| `web/style.css` | Reutilizar componentes e adicionar apenas estilos necessários e responsivos. |
| `web/sw.js` | Atualizar cache se necessário para servir os novos recursos conforme política existente. |

## Data & Contracts

Sem migração ou alteração de API. Solicitar `type=income`, `from`, `to` e `asset` à API existente; no cliente, selecionar todos ou `Dividendo`, `Juros Sobre Capital Próprio`, `Rendimento` por `movement_type`. Somar `operation_value` por `movement_date` (`YYYY-MM`) após todos os filtros. Tabela exibe data, `ticker`, `movement_type` e valor formatado em BRL; tratar textos externos como texto, não HTML.

## Verification Strategy

- **Unit tests:** Cobrir agregação decimal, ordenação mensal, filtros combinados e ausência de registros com teste automatizado apropriado ao ambiente existente.
- **Integration / E2E tests:** Verificar autenticação e compartilhamento das rotas; validar fluxo, filtros, gráfico, modo de privacidade, estado vazio e acessibilidade com MCP Playwright em desktop e 320px, sem erros de console.
- **Quality checks:** `go test ./...`, `go vet ./...`, `docker compose config` e verificar formatação Go com `gofmt`; registrar eventual ausência de `TEST_DATABASE_URL`, que causa skip dos testes PostgreSQL.
- Aplicar as skills `frontend-design`, `web-design-guidelines` e `impeccable` durante implementação e validação visual.
