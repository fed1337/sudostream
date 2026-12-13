package metadata

import "sudoStream/internal/textfold"

// SearchFoldVersion is the FoldSearchText generation stored on media_metadata.
// Bump it when the fold or the search index columns change so startup backfill
// rewrites search_document and the tsvector weights.
const SearchFoldVersion = 2

// FoldSearchText folds text for search indexing and queries.
// Display strings are never passed through this function.
func FoldSearchText(value string) string {
	return textfold.Fold(value)
}
