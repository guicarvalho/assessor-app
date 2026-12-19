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
