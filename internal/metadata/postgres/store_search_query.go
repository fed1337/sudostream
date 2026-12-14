package postgres

import (
	"context"
	"fmt"
	"sudoStream/internal/metadata"
	"time"

	"gorm.io/gorm"
)

const searchSelectList = `
library_id,
rel_path,
catalog_display_name,
catalog_sort_title,
catalog_show_key,
search_kind,
search_title,
catalog_year,
catalog_season,
catalog_episode,
catalog_episode_title,
indexed_at,
array_to_json(filter_hdr) AS hdr,
array_to_json(filter_subtitle_languages) AS subtitle_langs,
LEFT(COALESCE(
    NULLIF(effective_fields->>'description', ''),
    NULLIF(override_fields->>'description', ''),
    original_fields->>'description',
    ''
), 180) AS snippet,
CASE
    WHEN jsonb_typeof(effective_fields->'duration_seconds') = 'number'
        THEN (effective_fields->>'duration_seconds')::double precision
    WHEN jsonb_typeof(original_fields->'duration_seconds') = 'number'
        THEN (original_fields->>'duration_seconds')::double precision
    ELSE NULL
END AS duration_seconds,
`

type searchScanRow struct {
	HDR             []string `gorm:"column:hdr;serializer:json"`
	SubtitleLangs   []string `gorm:"column:subtitle_langs;serializer:json"`
	LibraryID       string
	RelPath         string
	DisplayName     string `gorm:"column:catalog_display_name"`
	ShowTitle       string `gorm:"column:catalog_sort_title"`
	ShowKey         string `gorm:"column:catalog_show_key"`
	SearchKind      string
	SearchTitle     string
	Year            *int   `gorm:"column:catalog_year"`
	Season          *int   `gorm:"column:catalog_season"`
	Episode         *int   `gorm:"column:catalog_episode"`
	EpisodeTitle    string `gorm:"column:catalog_episode_title"`
	IndexedAt       *time.Time
	Snippet         string
	DurationSeconds *float64 `gorm:"column:duration_seconds"`
	Score           float64
	EpisodeScore    float64
}

func (s *Store) scanSearchMatches(
	ctx context.Context,
	query metadata.SearchQuery,
	tsQuery string,
	trigram bool,
) ([]metadata.SearchMatch, error) {
	scoreSQL, scoreArgs := searchScoreSQL(query.Text, tsQuery, trigram)
	episodeSQL, episodeArgs := episodeScoreSQL(tsQuery)
	scoreArgs = append(scoreArgs, episodeArgs...)

	base := s.searchBase(ctx, query, tsQuery)
	var scanned []searchScanRow
	err := base.Select(searchSelectList+scoreSQL+" AS score, "+episodeSQL+" AS episode_score", scoreArgs...).
		Order("score DESC, rel_path ASC").
		Limit(searchCandidateLimit).
		Find(&scanned).Error
	if err != nil {
		return nil, fmt.Errorf("search metadata: %w", err)
	}

	matches := make([]metadata.SearchMatch, 0, len(scanned))
	for _, row := range scanned {
		matches = append(matches, scanToMatch(row))
	}

	return matches, nil
}

func (s *Store) searchBase(ctx context.Context, query metadata.SearchQuery, tsQuery string) *gorm.DB {
	base := s.db.WithContext(ctx).
		Table("media_metadata").
		Where("library_id IN ?", query.LibraryIDs).
		Where("trashed_at IS NULL").
		Where("rel_path <> ? AND rel_path NOT LIKE ?", ".trash", ".trash/%").
		Where(`rel_path !~ ?`, `(^|/)\.`)
	base = applyTokenMatch(base, query.Tokens, tsQuery)
	if query.YearFrom != nil {
		base = base.Where("catalog_year >= ?", *query.YearFrom)
	}
	if query.YearTo != nil {
		base = base.Where("catalog_year <= ?", *query.YearTo)
	}
	if query.ShowKey != "" {
		base = base.Where("catalog_show_key = ?", query.ShowKey)
	}
	if query.Filters.TitleOnly {
		base = applyTitleMatch(base, query.Tokens)
	}
	base = applyQuerySyntax(base, query)

	return applySearchFilters(base, query.Filters)
}

func queryHasMatch(query metadata.SearchQuery) bool {
	return len(query.Tokens) > 0 || len(query.Phrases) > 0 || query.Season != nil || query.Episode != nil
}

func applyQuerySyntax(base *gorm.DB, query metadata.SearchQuery) *gorm.DB {
	for _, phrase := range query.Phrases {
		pattern := "%" + metadata.EscapeILIKEToken(phrase) + "%"
		base = base.Where("search_document ILIKE ? ESCAPE '\\'", pattern)
	}
	for _, token := range query.Exclude {
		pattern := "%" + metadata.EscapeILIKEToken(token) + "%"
		base = base.Where("NOT (search_document ILIKE ? ESCAPE '\\')", pattern)
	}
	if query.Season != nil {
		base = base.Where("catalog_season = ?", *query.Season)
	}
	if query.Episode != nil {
		base = base.Where("catalog_episode = ?", *query.Episode)
	}

	return base
}

func applyTokenMatch(base *gorm.DB, tokens []string, tsQuery string) *gorm.DB {
	for _, token := range tokens {
		pattern := "%" + metadata.EscapeILIKEToken(token) + "%"
		if tsQuery == "" {
			base = base.Where("search_document ILIKE ? ESCAPE '\\'", pattern)

			continue
		}
		base = base.Where(
			"(search_tsv @@ to_tsquery('simple', ?) OR search_document ILIKE ? ESCAPE '\\')",
			tsQuery,
			pattern,
		)
	}

	return base
}

func searchScoreSQL(text, tsQuery string, trigram bool) (string, []any) {
	like := metadata.EscapeILIKEToken(text)
	useTrigram := trigram && text != ""
	score := `(
		CASE WHEN ? <> '' AND search_tsv @@ to_tsquery('simple', ?)
			THEN ts_rank_cd(search_tsv, to_tsquery('simple', ?)) ELSE 0 END
		+ CASE WHEN search_title = ? THEN 1.5
			WHEN search_title LIKE ? || '%' ESCAPE '\' THEN 0.75 ELSE 0 END
		+ ` + trigramScoreSQL(useTrigram) + `
		+ CASE WHEN ? <> '' AND search_tsv @@ to_tsquery('simple', ?) THEN 0 ELSE 0.01 END
	)`
	args := []any{tsQuery, tsQuery, tsQuery, text, like}
	if useTrigram {
		args = append(args, text, like, like, like, text)
	}
	args = append(args, tsQuery, tsQuery)

	return score, args
}

func trigramScoreSQL(enabled bool) string {
	if !enabled {
		return "0"
	}

	return `CASE WHEN (
		search_title = ? OR search_title LIKE ? || '%' ESCAPE '\'
		OR search_title LIKE '% ' || ? || '%' ESCAPE '\'
		OR search_title LIKE '% ' || ? ESCAPE '\'
	) THEN public.word_similarity(?, search_title) ELSE 0 END`
}

func episodeScoreSQL(tsQuery string) (string, []any) {
	return `CASE WHEN ? <> '' AND search_kind = 'series_episode'
		AND search_episode_tsv @@ to_tsquery('simple', ?)
		THEN ts_rank_cd(search_episode_tsv, to_tsquery('simple', ?)) ELSE 0 END`,
		[]any{tsQuery, tsQuery, tsQuery}
}

func scanToMatch(row searchScanRow) metadata.SearchMatch {
	match := metadata.SearchMatch{
		HDR:             row.HDR,
		SubtitleLangs:   row.SubtitleLangs,
		LibraryID:       row.LibraryID,
		RelPath:         row.RelPath,
		DisplayName:     row.DisplayName,
		ShowTitle:       row.ShowTitle,
		ShowKey:         row.ShowKey,
		SearchKind:      row.SearchKind,
		SearchTitle:     row.SearchTitle,
		Score:           row.Score,
		EpisodeScore:    row.EpisodeScore,
		Year:            row.Year,
		Season:          row.Season,
		Episode:         row.Episode,
		EpisodeTitle:    row.EpisodeTitle,
		DurationSeconds: row.DurationSeconds,
		Snippet:         row.Snippet,
	}
	if row.IndexedAt != nil {
		match.IndexedAt = row.IndexedAt.UTC()
	}

	return match
}
