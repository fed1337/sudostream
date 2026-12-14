-- +goose Up
CREATE TABLE media_metadata_layers (
    library_id  UUID        NOT NULL REFERENCES libraries (id) ON DELETE CASCADE,
    rel_path    TEXT        NOT NULL,
    source      TEXT        NOT NULL,
    scheme      TEXT        NOT NULL DEFAULT '',
    fields      JSONB       NOT NULL DEFAULT '{}',
    raw         JSONB       NOT NULL DEFAULT '{}',
    observed_at TIMESTAMPTZ,
    PRIMARY KEY (library_id, rel_path, source)
);

ALTER TABLE media_metadata
    ADD COLUMN IF NOT EXISTS effective_fields JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS field_sources JSONB NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS identity_conflict BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE media_metadata
    DROP COLUMN IF EXISTS identity_conflict,
    DROP COLUMN IF EXISTS field_sources,
    DROP COLUMN IF EXISTS effective_fields;

DROP TABLE IF EXISTS media_metadata_layers;
