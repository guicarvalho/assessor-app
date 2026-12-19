# Contract: Recommendations API & Schema

## Schema Delta (`migrations/003_recommendations.sql`)

```sql
CREATE TABLE recommendations (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recommended_date date NOT NULL,
    notes text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'executed', 'discarded')),
    created_by_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    created_by_name text NOT NULL CHECK (btrim(created_by_name) <> ''),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE recommendation_items (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recommendation_id uuid NOT NULL REFERENCES recommendations(id) ON DELETE CASCADE,
    position integer NOT NULL CHECK (position >= 0),
    operation text NOT NULL CHECK (operation IN ('buy', 'sell')),
    asset_class text NOT NULL CHECK (btrim(asset_class) <> ''),
    asset text NOT NULL CHECK (btrim(asset) <> ''),
    target_type text NOT NULL CHECK (target_type IN ('total', 'amount')),
    amount_brl numeric(18,2),
    UNIQUE (recommendation_id, position),
    CHECK (
        (operation = 'buy' AND target_type = 'amount' AND amount_brl IS NOT NULL AND amount_brl > 0)
        OR (operation = 'sell' AND (
            (target_type = 'total' AND amount_brl IS NULL)
            OR (target_type = 'amount' AND amount_brl IS NOT NULL AND amount_brl > 0)
        ))
    )
);

CREATE INDEX recommendations_date_created_idx ON recommendations (recommended_date DESC, created_at DESC);
CREATE INDEX recommendations_status_date_idx ON recommendations (status, recommended_date DESC, created_at DESC);
CREATE INDEX recommendation_items_rec_pos_idx ON recommendation_items (recommendation_id, position);
```

## Canonical Enums

- `status`: `pending` (`Pendente`), `executed` (`Executada`), `discarded` (`Descartada`).
- `operation`: `buy` (`Comprar`), `sell` (`Vender`).
- `target_type`: `total` (`Total`), `amount` (valor em `BRL`).
- `asset_class` (mesma lista canônica de `internal/csvimport/import.go` e `web/app.js`):
  `ações`, `FIIs`, `ETFs`, `ETFs internacionais`, `CDBs`, `títulos públicos`, `fundos`, `stocks`, `REITs`, `bonds`, `outros`.

## DTO (`Recommendation`)

```json
{
  "id": "uuid",
  "recommended_date": "2026-12-19",
  "notes": "Troca de FII logístico por tijolo",
  "status": "pending",
  "created_by_name": "Gestor",
  "created_at": "2026-12-19T16:30:00Z",
  "updated_at": "2026-12-19T16:30:00Z",
  "items": [
    {
      "id": "uuid",
      "operation": "sell",
      "asset_class": "FIIs",
      "asset": "XPLG11",
      "target_type": "total",
      "amount_brl": null
    },
    {
      "id": "uuid",
      "operation": "buy",
      "asset_class": "FIIs",
      "asset": "IMBB11",
      "target_type": "amount",
      "amount_brl": "18500.00"
    }
  ]
}
```

## Access Matrix

| Route | Unauthenticated | `manager` | `owner` | CSRF |
|---|---|---|---|---|
| `GET /recommendations`, `/recommendations.html` | `302 /login` | `200` | `200` | N/A |
| `GET /recommendations.js` | `401 JSON` | `200` | `200` | N/A |
| `GET /api/recommendations` | `401 JSON` | `200` | `200` | N/A |
| `POST /api/recommendations` | `401 JSON` | `201` | `201` | `protectCSRF` |
| `PATCH /api/recommendations/{id}` | `401 JSON` | `200` | `200` | `protectCSRF` |
| `DELETE /api/recommendations/{id}` | `401 JSON` | `204` | `204` | `protectCSRF` |

Todas as rotas autenticadas retornam `Cache-Control: no-store`.

## Endpoints

### `GET /api/recommendations`
- Query opcional: `status` (`pending` | `executed` | `discarded`). Omitido ou vazio retorna todas.
- Resposta `200`: `{"recommendations": [Recommendation, ...]}` ordenada por `recommended_date DESC, created_at DESC, id DESC`.
- Erro `400`: `{"error": "..."}` se `status` for inválido.

### `POST /api/recommendations`
- `Content-Type: application/json` (corpo limitado a 64 KiB).
- Request:
```json
{
  "recommended_date": "2026-12-19",
  "notes": "Opcional",
  "items": [
    { "operation": "sell", "asset_class": "FIIs", "asset": "XPLG11", "target_type": "total", "amount_brl": null },
    { "operation": "buy", "asset_class": "FIIs", "asset": "IMBB11", "target_type": "amount", "amount_brl": "18500.00" }
  ]
}
```
- Validações: `recommended_date` formato `YYYY-MM-DD` válido; `len(items) >= 1`; `operation` em `{buy, sell}`; `asset_class` na lista canônica; `asset` não vazio após trim; `buy` exige `target_type=amount` e `amount_brl > 0` (decimal com até 2 casas); `sell` exige `target_type=total` (`amount_brl == null`) ou `target_type=amount` (`amount_brl > 0`).
- Resposta `201`: `{"recommendation": Recommendation}` com `status: "pending"` e autor derivado da sessão (`auth.UserFromContext`).
- Erros: `400` (payload/validação inválida), `413` (corpo excede limite), `415` (`Content-Type` inválido).

### `PATCH /api/recommendations/{id}`
- `Content-Type: application/json`.
- Request: `{"status": "pending" | "executed" | "discarded"}`.
- Resposta `200`: `{"recommendation": Recommendation}`.
- Erros: `400` (ID ou status inválido), `404` (não encontrada), `415`.

### `DELETE /api/recommendations/{id}`
- Resposta `204` (sem corpo).
- Erros: `400` (ID inválido), `404` (não encontrada).
