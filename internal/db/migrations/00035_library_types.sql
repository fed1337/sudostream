-- +goose Up
UPDATE libraries
SET type = 'film'
WHERE type IN ('photos', 'other');

ALTER TABLE libraries DROP CONSTRAINT IF EXISTS libraries_type_check;
ALTER TABLE libraries ALTER COLUMN type DROP DEFAULT;
ALTER TABLE libraries
    ADD CONSTRAINT libraries_type_check CHECK (type IN ('film', 'series', 'music'));

-- +goose Down
ALTER TABLE libraries DROP CONSTRAINT IF EXISTS libraries_type_check;
ALTER TABLE libraries ALTER COLUMN type SET DEFAULT 'other';
ALTER TABLE libraries
    ADD CONSTRAINT libraries_type_check CHECK (type IN ('film', 'series', 'music', 'photos', 'other'));
