CREATE TABLE portfolio_snapshots (
    data_base date PRIMARY KEY,
    content_hash text NOT NULL,
    version bigint NOT NULL DEFAULT 1
);

CREATE TABLE portfolio_positions (
    data_base date NOT NULL REFERENCES portfolio_snapshots(data_base) ON DELETE CASCADE,
    institution text NOT NULL,
    account text NOT NULL,
    asset_id text NOT NULL,
    asset text NOT NULL,
    class text NOT NULL,
    currency text NOT NULL,
    market_value numeric NOT NULL,
    issuer text,
    country text,
    quantity numeric,
    average_price numeric,
    PRIMARY KEY (data_base, institution, account, asset_id)
);

CREATE TABLE historical_rates (
    data_base date NOT NULL REFERENCES portfolio_snapshots(data_base) ON DELETE CASCADE,
    currency text NOT NULL,
    rate numeric,
    source text NOT NULL,
    effective_date date,
    PRIMARY KEY (data_base, currency),
    CHECK ((rate IS NULL AND effective_date IS NULL) OR (rate > 0 AND effective_date IS NOT NULL))
);
