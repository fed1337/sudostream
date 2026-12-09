-- +goose Up
ALTER TABLE users
    ADD COLUMN subtitle_mode TEXT NOT NULL DEFAULT 'off',
    ADD COLUMN subtitle_language_prefs JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE users
    ADD CONSTRAINT users_subtitle_mode_check
    CHECK (subtitle_mode IN ('off', 'forceOff', 'prefer'));

-- +goose Down
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_subtitle_mode_check;

ALTER TABLE users
    DROP COLUMN IF EXISTS subtitle_mode,
    DROP COLUMN IF EXISTS subtitle_language_prefs;
