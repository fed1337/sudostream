-- +goose Up
ALTER TABLE users
    ADD COLUMN auto_enable_subtitles BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN subtitle_language_prefs JSONB NOT NULL DEFAULT '[]'::jsonb;

-- +goose Down
ALTER TABLE users
    DROP COLUMN IF EXISTS auto_enable_subtitles,
    DROP COLUMN IF EXISTS subtitle_language_prefs;
