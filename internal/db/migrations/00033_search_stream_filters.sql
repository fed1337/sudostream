-- +goose Up
ALTER TABLE media_metadata
    ADD COLUMN IF NOT EXISTS filter_subtitle_languages TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_hdr TEXT[] NOT NULL DEFAULT '{}';

CREATE INDEX IF NOT EXISTS media_metadata_filter_subtitles_idx
    ON media_metadata USING GIN (filter_subtitle_languages);
CREATE INDEX IF NOT EXISTS media_metadata_filter_hdr_idx
    ON media_metadata USING GIN (filter_hdr);

-- +goose Down
DROP INDEX IF EXISTS media_metadata_filter_hdr_idx;
DROP INDEX IF EXISTS media_metadata_filter_subtitles_idx;

ALTER TABLE media_metadata
    DROP COLUMN IF EXISTS filter_hdr,
    DROP COLUMN IF EXISTS filter_subtitle_languages;
