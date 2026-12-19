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

CREATE INDEX recommendations_date_created_idx ON recommendations (recommended_date DESC, created_at DESC, id DESC);
CREATE INDEX recommendations_status_date_idx ON recommendations (status, recommended_date DESC, created_at DESC, id DESC);
CREATE INDEX recommendation_items_rec_pos_idx ON recommendation_items (recommendation_id, position);
