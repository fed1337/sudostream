-- +goose Up
ALTER TABLE media_metadata
    ADD COLUMN search_tsv tsvector NOT NULL DEFAULT ''::tsvector,
    ADD COLUMN search_episode_tsv tsvector NOT NULL DEFAULT ''::tsvector,
    ADD COLUMN search_title TEXT NOT NULL DEFAULT '',
    ADD COLUMN search_kind TEXT NOT NULL DEFAULT '',
    ADD COLUMN indexed_at TIMESTAMPTZ;

UPDATE media_metadata
SET indexed_at = probed_at
WHERE indexed_at IS NULL AND probed_at IS NOT NULL;

CREATE INDEX media_metadata_search_tsv_idx
    ON media_metadata USING gin (search_tsv);

CREATE INDEX media_metadata_search_episode_tsv_idx
    ON media_metadata USING gin (search_episode_tsv);

-- +goose Down
DROP INDEX IF EXISTS media_metadata_search_episode_tsv_idx;
DROP INDEX IF EXISTS media_metadata_search_tsv_idx;

ALTER TABLE media_metadata
    DROP COLUMN IF EXISTS indexed_at,
    DROP COLUMN IF EXISTS search_kind,
    DROP COLUMN IF EXISTS search_title,
    DROP COLUMN IF EXISTS search_episode_tsv,
    DROP COLUMN IF EXISTS search_tsv;
