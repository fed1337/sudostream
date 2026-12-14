-- +goose Up
ALTER TABLE library_provider_settings
    ADD COLUMN IF NOT EXISTS dialog_write_target TEXT NOT NULL DEFAULT 'db',
    ADD COLUMN IF NOT EXISTS allow_file_writes BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS remux_async_mb INTEGER NOT NULL DEFAULT 2048;

-- +goose Down
ALTER TABLE library_provider_settings
    DROP COLUMN IF EXISTS remux_async_mb,
    DROP COLUMN IF EXISTS allow_file_writes,
    DROP COLUMN IF EXISTS dialog_write_target;
