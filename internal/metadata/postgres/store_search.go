package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/metadata"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const suggestMinSimilarity = 0.4

type searchCapabilities struct {
	pgTrgm bool
}

func textArrayExpr(values []string) clause.Expr {
	if len(values) == 0 {
		return clause.Expr{SQL: "ARRAY[]::text[]"}
	}
	placeholders := make([]string, len(values))
	args := make([]any, len(values))
	for i, value := range values {
		placeholders[i] = "?"
		args[i] = value
	}

	return clause.Expr{
		SQL:  "ARRAY[" + strings.Join(placeholders, ",") + "]::text[]",
		Vars: args,
	}
}

func (s *Store) refreshSearchDocument(ctx context.Context, libraryID, relPath string) error {
	return s.refreshDerivedColumns(ctx, libraryID, relPath)
}

func (s *Store) refreshDerivedColumns(ctx context.Context, libraryID, relPath string) error {
	row, err := s.Get(ctx, libraryID, relPath)
	if errors.Is(err, metadata.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	libraryType, typeErr := s.libraryType(ctx, libraryID)
	if typeErr != nil {
		slog.Warn("catalog denorm: library type lookup failed",
			columnLibraryID, libraryID, "err", typeErr)
		libraryType = access.LibraryTypeOther
	}
	user, provider, providerSource := metadata.SplitRowLayers(row)
	resolved := metadata.ResolveFields(
		libraryType, relPath, row.Original, user, provider, providerSource,
	)
	err = s.upsertLayer(
		ctx,
		libraryID,
		relPath,
		metadata.SourceFilename,
		"",
		metadata.FilenameCanonical(libraryType, relPath),
		nil,
		time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	effectiveRaw, err := encodeFields(resolved.Fields)
	if err != nil {
		return err
	}
	sourcesRaw, err := encodeFields(resolved.Sources)
	if err != nil {
		return err
	}
	document := metadata.BuildSearchDocument(relPath, resolved.Video, metadata.VideoFields{})
	denorm := metadata.CatalogDenormFrom(
		libraryType, relPath, resolved.Video, metadata.StoredOverride{},
	)
	index := metadata.BuildSearchIndex(libraryType, relPath, resolved.Video, metadata.VideoFields{})
	filters := metadata.FilterColumnsFrom(resolved.Fields)

	err = s.db.WithContext(ctx).
		Model(&metadataModel{}).
		Where("library_id = ? AND rel_path = ?", libraryID, relPath).
		Updates(map[string]any{
			"search_document":           document,
			"search_fold_version":       metadata.SearchFoldVersion,
			"search_title":              index.Title,
			"search_kind":               index.Kind,
			"search_tsv":                searchVectorExpr(index),
			"search_episode_tsv":        episodeVectorExpr(index),
			"catalog_show_key":          denorm.ShowKey,
			"catalog_season":            denorm.Season,
			"catalog_episode":           denorm.Episode,
			"catalog_sort_title":        denorm.SortTitle,
			"catalog_year":              denorm.Year,
			"catalog_episode_title":     denorm.EpisodeTitle,
			"catalog_display_name":      denorm.DisplayName,
			"effective_fields":          effectiveRaw,
			"field_sources":             sourcesRaw,
			columnIdentityConflict:      resolved.Conflict,
			"filter_version":            metadata.SearchFilterVersion,
			"filter_genres":             textArrayExpr(filters.Genres),
			"filter_height":             filters.Height,
			"filter_video_codec":        filters.VideoCodec,
			"filter_audio_languages":    textArrayExpr(filters.AudioLanguages),
			"filter_subtitle_languages": textArrayExpr(filters.SubtitleLanguages),
			"filter_hdr":                textArrayExpr(filters.HDR),
			"filter_duration_seconds":   filters.DurationSeconds,
			"filter_people":             textArrayExpr(filters.People),
			"filter_collection":         filters.Collection,
			"filter_network":            filters.Network,
			"filter_studios":            textArrayExpr(filters.Studios),
			"filter_countries":          textArrayExpr(filters.Countries),
			"filter_rating":             filters.Rating,
			"filter_recorded_at":        filters.RecordedAt,
			"filter_device":             filters.Device,
		}).Error
	if err != nil {
		return fmt.Errorf("update derived metadata columns: %w", err)
	}

	return nil
}

func (s *Store) libraryType(ctx context.Context, libraryID string) (access.LibraryType, error) {
	var libType string
	err := s.db.WithContext(ctx).
		Table("libraries").
		Select("type").
		Where("id = ?", libraryID).
		Scan(&libType).Error
	if err != nil {
		return "", fmt.Errorf("lookup library type: %w", err)
	}
	if libType == "" {
		return access.LibraryTypeOther, nil
	}

	return access.LibraryType(libType), nil
}

// BackfillCatalogDenorm recomputes catalog_* and search_document for rows still at
// migration defaults (empty sort title) or an older FoldSearchText generation.
// Safe to call on every startup.
func (s *Store) BackfillCatalogDenorm(ctx context.Context) (int, error) {
	var keys []struct {
		LibraryID string
		RelPath   string
	}
	err := s.db.WithContext(ctx).
		Model(&metadataModel{}).
		Select(columnLibraryID, columnRelPath).
		Where(
			"catalog_sort_title = '' OR search_fold_version < ? OR effective_fields = '{}'::jsonb OR filter_version < ?",
			metadata.SearchFoldVersion,
			metadata.SearchFilterVersion,
		).
		Find(&keys).Error
	if err != nil {
		return 0, fmt.Errorf("list metadata for catalog denorm backfill: %w", err)
	}

	updated := 0
	for _, key := range keys {
		refreshErr := s.refreshDerivedColumns(ctx, key.LibraryID, key.RelPath)
		if refreshErr != nil {
			slog.Warn("catalog denorm backfill row failed",
				columnLibraryID, key.LibraryID, "path", key.RelPath, "err", refreshErr)

			continue
		}
		updated++
	}

	return updated, nil
}

func (s *Store) searchCaps(ctx context.Context) searchCapabilities {
	s.capsOnce.Do(func() {
		s.pgTrgm = extensionInstalled(s.db.WithContext(ctx), "pg_trgm")
		if !s.pgTrgm {
			slog.Warn("pg_trgm extension missing; search uses ILIKE without trigram ranking")
		}
	})

	return searchCapabilities{pgTrgm: s.pgTrgm}
}

func extensionInstalled(db *gorm.DB, name string) bool {
	var count int64
	err := db.Raw("SELECT count(*) FROM pg_extension WHERE extname = ?", name).Scan(&count).Error
	if err != nil {
		slog.Warn("detect postgres extension failed", "extension", name, "err", err)

		return false
	}

	return count > 0
}

func searchVectorExpr(index metadata.SearchIndex) clause.Expr {
	return gorm.Expr(
		"setweight(to_tsvector('simple', ?), 'A') || "+
			"setweight(to_tsvector('simple', ?), 'B') || "+
			"setweight(to_tsvector('simple', ?), 'C') || "+
			"setweight(to_tsvector('simple', ?), 'D')",
		index.WeightA, index.WeightB, index.WeightC, index.WeightD,
	)
}

func episodeVectorExpr(index metadata.SearchIndex) clause.Expr {
	return gorm.Expr(
		"setweight(to_tsvector('simple', ?), 'B') || setweight(to_tsvector('simple', ?), 'D')",
		index.EpisodeTitle, index.EpisodeBody,
	)
}

const searchCandidateLimit = 5000

// Search returns indexed files matching every token. Grouping and paging happen
// in metadata.PresentSearch. tokens and Text must already be folded.
func (s *Store) Search(ctx context.Context, query metadata.SearchQuery) ([]metadata.SearchMatch, error) {
	if len(query.LibraryIDs) == 0 || !queryHasMatch(query) {
		return nil, nil
	}

	caps := s.searchCaps(ctx)
	tsQuery := metadata.SearchTSQuery(query.Tokens)
	rows, err := s.scanSearchMatches(ctx, query, tsQuery, caps.pgTrgm)
	if err != nil {
		return nil, err
	}

	return rows, nil
}

// SuggestTitle returns the closest indexed display name when a query misses.
func (s *Store) SuggestTitle(ctx context.Context, libraryIDs []string, text string) (string, error) {
	if !s.searchCaps(ctx).pgTrgm || strings.TrimSpace(text) == "" || len(libraryIDs) == 0 {
		return "", nil
	}

	var title string
	err := s.db.WithContext(ctx).Raw(`
		SELECT catalog_display_name
		FROM media_metadata
		WHERE library_id IN ?
			AND trashed_at IS NULL
			AND catalog_display_name <> ''
			AND public.word_similarity(?, search_title) > ?
		ORDER BY public.word_similarity(?, search_title) DESC
		LIMIT 1
	`, libraryIDs, text, suggestMinSimilarity, text).Scan(&title).Error
	if err != nil {
		return "", fmt.Errorf("suggest search title: %w", err)
	}
	if metadata.FoldSearchText(title) == text {
		return "", nil
	}

	return title, nil
}
