# Implementation Plan: Carteira consolidada local

- **Spec:** `specs/001-portfolio-dashboard/spec.md`

## Summary

Aplicação Go local serve o dashboard e disponibiliza consultas MCP de leitura sobre a mesma lógica de carteira. PostgreSQL armazena importações confirmadas e taxas históricas; Docker Compose inicia aplicação e banco. A cotação vem de fonte oficial do Banco Central, com indisponibilidade explicitada.

## Architectural Decisions

- **Decision:** Go, PostgreSQL e Docker Compose, com portas publicadas somente em loopback.
  - **Rationale:** escolhas do usuário e isolamento da entrega local.
  - **Alternatives considered:** banco e execução sem containers; não atendem à escolha informada.
- **Decision:** uma aplicação para dashboard e MCP, compartilhando cálculo e acesso aos dados.
  - **Rationale:** evita divergências entre consumidores.
  - **Alternatives considered:** serviços separados, desnecessários nesta etapa.
- **Decision:** consultar PTAX do Banco Central, usando cotação de venda em reais por unidade quando disponível; registrar fonte e data efetiva.
  - **Rationale:** fonte oficial e critério consistente de conversão.
  - **Alternatives considered:** fonte comercial, desnecessária para esta etapa.

## Affected Areas

| Area / File | Change |
|---|---|
| `compose.yaml`, `Dockerfile` | Inicialização local e banco persistente. |
| `cmd/`, `internal/` | Aplicação Go, importação, cálculo, câmbio e MCP. |
| `migrations/` | Esquema PostgreSQL. |
| `web/` | Dashboard, revisão de importação e template CSV. |
| `tests/` | Integração e fluxos de interface. |

## Data & Contracts

Persistir cada data confirmada com suas posições e taxas históricas; substituir uma data em transação após confirmação explícita. Guardar valores decimais exatos e distinguir taxa ausente. Validação e revisão não alteram dados publicados. Contrato CSV segue FR-001; MCP oferece resumo, posições paginadas e detalhe por ativo, sem ferramentas de escrita. A visão atual busca taxa mais recente elegível, preservando as taxas históricas registradas. Percentuais indisponíveis quando total incompleto ou não positivo.

- **Revisão:** cada upload gera prévia identificada por token aleatório, contendo dados validados e taxas propostas; cancelar descarta-a. Confirmar exige token válido e aceitação explícita de substituição. Hash dos dados normalizados identifica reenvio idêntico. A transação obtém `pg_advisory_xact_lock` pela data antes de ler ou escrever, inclusive se inexistente, verifica a versão vista na prévia e rejeita conflitos; posições e taxas são substituídas atomicamente.
- **MCP:** Streamable HTTP em `/mcp`, limitado a `127.0.0.1`. Ferramentas `portfolio_summary`, `portfolio_positions` e `portfolio_asset` aceitam `date` ISO opcional; ausência seleciona visão atual, presença seleciona histórico. `portfolio_positions` aceita `limit` de 1 a 100 (padrão 50) e `cursor` opaco opcional; retorna `items` e `next_cursor` nulo ao terminar. `portfolio_asset` exige `asset_id`. Respostas incluem `data_base`, `mode`, `rates`, `warnings` e dados; inexistência retorna resultado vazio explícito. Não há ferramentas de escrita.
- **Câmbio:** consultar a lista `Moedas` e `CotacaoMoedaPeriodo` da [PTAX do Banco Central](https://www.bcb.gov.br/conteudo/dadosabertos/BCBDepin/gnastportal-dados-abertostaxas-de-cambio---todos-os-boletins-diarios.pdf), em intervalos retroativos até o início da série disponível, sem corte de 30 dias. Selecionar o registro de maior `dataHoraCotacao` até a data solicitada e usar `cotacaoVenda` positiva, expressa em reais por unidade; paridades A/B são relativas ao dólar e não são usadas para converter. Moeda não listada, série sem valor elegível ou falha de consulta gera taxa pendente, nunca zero. A visão atual consulta na abertura; confirmação registra a taxa da data-base. A cobertura depende das moedas publicadas pelo Banco Central.
- **Schema MCP:** valores decimais são strings de ponto decimal e ausências são `null`. Cada resposta estruturada contém `status` (`ok` ou `not_found`), `data_base` (data ISO ou null), `mode` (`current` ou `historical`), `rates` (lista de `{currency, value, source, effective_date}`, com value e effective_date nulos quando pendentes), `warnings` (lista de `{code, message}`), e `data`. Resumo: `data` contém `total_brl` (null se incompleto), `known_subtotal_brl`, `complete` e `groups` (lista `{dimension, label, value_brl, percent}`, percent null quando indisponível). Posições: `data` contém `items` (lista de posição) e `next_cursor` (string ou null). Detalhe: `data` é posição ou null. Cada posição contém `asset_id`, `asset`, `class`, `issuer`, `country`, `original_values` (lista `{currency, value_original}` agrupada por moeda), `value_brl` (null se alguma conversão estiver pendente) e `accounts`, lista `{institution, account, currency, quantity, average_price, value_original, value_brl}`; opcionais ausentes são null. Sem carteira ou ativo, `status=not_found` e `data=null`. Argumentos inválidos e cursor inválido retornam erro MCP `-32602`, falha interna `-32603`. Ordenar posições por `asset_id` em ordem binária; cursor opaco codifica último `asset_id`, data, modo, versão da carteira e versão imutável do conjunto de taxas usado na primeira página; páginas seguintes usam esse mesmo conjunto. Mudança de versão da carteira ou indisponibilidade do conjunto de taxas invalida cursor com `-32602`. Retornar `next_cursor=null` ao fim.


## Verification Strategy

- **Unit tests:** validação CSV, duplicatas, arredondamento, agrupamento, cálculo parcial e escolha de taxa elegível.
- **Integration / E2E tests:** confirmação atômica, substituição, histórico, cotações simuladas e equivalência dashboard/MCP; validar fluxos desktop e 320 px, teclado, acessibilidade e console via MCP Playwright.
- **Quality checks:** `go test ./...`, `go vet ./...`, `gofmt` e validação de `docker compose config`; executar testes de integração com PostgreSQL.

