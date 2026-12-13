-- +goose Up
ALTER TABLE media_metadata
    ADD COLUMN IF NOT EXISTS filter_version INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS filter_genres TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_height INTEGER,
    ADD COLUMN IF NOT EXISTS filter_video_codec TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS filter_audio_languages TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_duration_seconds DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS filter_people TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_collection TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS filter_network TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS filter_studios TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_countries TEXT[] NOT NULL DEFAULT '{}',
    ADD COLUMN IF NOT EXISTS filter_rating TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS filter_recorded_at TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS filter_device TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS media_metadata_filter_genres_idx
    ON media_metadata USING GIN (filter_genres);
CREATE INDEX IF NOT EXISTS media_metadata_filter_people_idx
    ON media_metadata USING GIN (filter_people);
CREATE INDEX IF NOT EXISTS media_metadata_filter_audio_idx
    ON media_metadata USING GIN (filter_audio_languages);

-- +goose Down
DROP INDEX IF EXISTS media_metadata_filter_audio_idx;
DROP INDEX IF EXISTS media_metadata_filter_people_idx;
DROP INDEX IF EXISTS media_metadata_filter_genres_idx;

ALTER TABLE media_metadata
    DROP COLUMN IF EXISTS filter_device,
    DROP COLUMN IF EXISTS filter_recorded_at,
    DROP COLUMN IF EXISTS filter_rating,
    DROP COLUMN IF EXISTS filter_countries,
    DROP COLUMN IF EXISTS filter_studios,
    DROP COLUMN IF EXISTS filter_network,
    DROP COLUMN IF EXISTS filter_collection,
    DROP COLUMN IF EXISTS filter_people,
    DROP COLUMN IF EXISTS filter_duration_seconds,
    DROP COLUMN IF EXISTS filter_audio_languages,
    DROP COLUMN IF EXISTS filter_video_codec,
    DROP COLUMN IF EXISTS filter_height,
    DROP COLUMN IF EXISTS filter_genres,
    DROP COLUMN IF EXISTS filter_version;
