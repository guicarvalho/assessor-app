CREATE TABLE manager_letters (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    competence text NOT NULL UNIQUE CHECK (competence ~ '^\d{4}-(0[1-9]|1[0-2])$'),
    title text NOT NULL CHECK (btrim(title) <> ''),
    executive_summary text NOT NULL DEFAULT '',
    global_scenario text NOT NULL DEFAULT '',
    national_scenario text NOT NULL DEFAULT '',
    portfolio_strategy text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
    author_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    author_name text NOT NULL CHECK (btrim(author_name) <> ''),
    published_at timestamptz,
    owner_read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (
        (status = 'draft' AND published_at IS NULL AND owner_read_at IS NULL)
        OR (status = 'published' AND published_at IS NOT NULL)
    )
);

CREATE TABLE manager_letter_pdfs (
    letter_id uuid PRIMARY KEY REFERENCES manager_letters(id) ON DELETE CASCADE,
    filename text NOT NULL CHECK (btrim(filename) <> ''),
    content_type text NOT NULL DEFAULT 'application/pdf' CHECK (content_type = 'application/pdf'),
    size_bytes integer NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 15728640),
    data bytea NOT NULL,
    uploaded_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX manager_letters_status_comp_idx ON manager_letters (status, competence DESC);
