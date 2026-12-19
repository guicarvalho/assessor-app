# Contract: B3 Movements API & Schema

## Schema Delta (`migrations/004_movements.sql`)

```sql
CREATE TABLE b3_movements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    movement_date date NOT NULL,
    direction text NOT NULL CHECK (direction IN ('Credito', 'Debito')),
    movement_type text NOT NULL CHECK (btrim(movement_type) <> ''),
    event_type text NOT NULL CHECK (event_type IN ('buy', 'sell', 'income')),
    ticker text NOT NULL CHECK (btrim(ticker) <> ''),
    product text NOT NULL CHECK (btrim(product) <> ''),
    institution text NOT NULL CHECK (btrim(institution) <> ''),
    quantity numeric NOT NULL,
    unit_price numeric,
    operation_value numeric(18,2) NOT NULL,
    natural_key_hash text NOT NULL UNIQUE,
    imported_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX b3_movements_date_idx ON b3_movements (movement_date DESC, id DESC);
CREATE INDEX b3_movements_event_date_idx ON b3_movements (event_type, movement_date DESC, id DESC);
CREATE INDEX b3_movements_ticker_date_idx ON b3_movements (ticker, movement_date DESC, id DESC);
```

## Canonical Enums & Classification

- `event_type`:
  - `buy`: `Movimentação == "Transferência - Liquidação"` e `Entrada/Saída == "Credito"`
  - `sell`: `Movimentação == "Transferência - Liquidação"` e `Entrada/Saída == "Debito"`
  - `income`: `Movimentação` em `{"Dividendo", "Juros Sobre Capital Próprio", "Rendimento"}`
- Demais valores de `Movimentação`: ignorados sem erro e contabilizados em `unsupported_count`.
- `natural_key_hash`: SHA-256 hex canônico dos 8 campos da chave natural (`movement_date`, `direction`, `movement_type`, `product`, `institution`, `quantity`, `unit_price`, `operation_value`).

## Access Matrix

| Route | Unauthenticated | `manager` | `owner` | CSRF |
|---|---|---|---|---|
| `GET /movements`, `/movements.html` | `302 /login` | `200` | `200` | N/A |
| `GET /movements.js` | `401 JSON` | `200` | `200` | N/A |
| `GET /api/movements` | `401 JSON` | `200` | `200` | N/A |
| `POST /api/movements/import` | `401 JSON` | `403 JSON` | `200` | `protectCSRF` |
| `POST /api/movements/import/{token}/confirm` | `401 JSON` | `403 JSON` | `200` | `protectCSRF` |
| `DELETE /api/movements/import/{token}` | `401 JSON` | `403 JSON` | `200` | `protectCSRF` |

Todas as rotas autenticadas retornam `Cache-Control: no-store`.

## Endpoints

### `POST /api/movements/import`
- `multipart/form-data` com campo `arquivo` (`.xlsx`, limite 10 MiB).
- Valida extensão `.xlsx`, integridade do workbook e presença das 8 colunas obrigatórias (`Entrada/Saída`, `Data`, `Movimentação`, `Produto`, `Instituição`, `Quantidade`, `Preço unitário`, `Valor da Operação`).
- Resposta `200`:
```json
{
  "token": "64-hex-chars",
  "summary": {
    "new_count": 12,
    "duplicate_count": 3,
    "unsupported_count": 2,
    "totals_by_type": {
      "buy": { "count": 4, "total_brl": "15200.00" },
      "sell": { "count": 1, "total_brl": "3100.50" },
      "income": { "count": 7, "total_brl": "845.32" }
    }
  }
}
```
- `totals_by_type` contabiliza os registros **novos** a serem importados por tipo de evento.
- Erros: `400` (`{"error": "..."}`) para arquivo ausente, formato não `.xlsx`, XLSX corrompido, colunas obrigatórias ausentes ou dados inválidos em linhas suportadas; `413` se exceder limite de tamanho.

### `POST /api/movements/import/{token}/confirm`
- Grava os registros novos da prévia em transação única usando `ON CONFLICT (natural_key_hash) DO NOTHING` e remove o token da memória.
- Resposta `200`: `{"inserted": 12}`.
- Erros: `404` (`{"error": "Prévia não encontrada"}`) se token inexistente ou expirado (TTL 1h).

### `DELETE /api/movements/import/{token}`
- Descarta a prévia pendente sem gravar dados.
- Resposta `200`: `{"ok": true}`.
- Erros: `404` se token inexistente ou expirado.

### `GET /api/movements`
- Query params opcionais:
  - `from`: `YYYY-MM-DD` (data inicial inclusiva)
  - `to`: `YYYY-MM-DD` (data final inclusiva)
  - `type`: `buy` | `sell` | `income`
  - `asset`: filtro case-insensitive por `ticker` ou `product`
- Resposta `200`:
```json
{
  "movements": [
    {
      "id": "uuid",
      "movement_date": "2026-03-15",
      "direction": "Credito",
      "movement_type": "Dividendo",
      "event_type": "income",
      "ticker": "PETR4",
      "product": "PETR4 - PETROLEO BRASILEIRO S.A. PETROBRAS",
      "institution": "XP INVESTIMENTOS CCTVM S/A",
      "quantity": "100",
      "unit_price": "1.25",
      "operation_value": "125.00"
    }
  ],
  "income_total_brl": "845.32",
  "tickers": ["HGLG11", "PETR4"]
}
```
- `income_total_brl`: soma de `operation_value` de todos os registros com `event_type = 'income'` no recorte filtrado atual (`"0.00"` quando não houver proventos).
- Erros: `400` (`{"error": "..."}`) para `from`/`to` inválidos (`from > to` ou formato inválido) ou `type` inválido.
