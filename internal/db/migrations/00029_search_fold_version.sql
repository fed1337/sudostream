-- +goose Up
-- 0 means search_document has not been folded by metadata.FoldSearchText.
-- Startup backfill rewrites rows below metadata.SearchFoldVersion.
ALTER TABLE media_metadata
    ADD COLUMN IF NOT EXISTS search_fold_version INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE media_metadata
    DROP COLUMN IF EXISTS search_fold_version;
