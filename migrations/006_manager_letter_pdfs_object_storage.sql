TRUNCATE TABLE manager_letter_pdfs;

ALTER TABLE manager_letter_pdfs
    DROP COLUMN data,
    ADD COLUMN object_key text NOT NULL UNIQUE CHECK (btrim(object_key) <> '');
