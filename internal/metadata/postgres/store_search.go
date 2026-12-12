package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sudoStream/internal/access"
	"sudoStream/internal/metadata"

	"gorm.io/gorm"
)

type searchCapabilities struct {
	pgTrgm bool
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

	document := metadata.BuildSearchDocument(relPath, row.Original, row.Override.VideoFields)
	libraryType, typeErr := s.libraryType(ctx, libraryID)
	if typeErr != nil {
		slog.Warn("catalog denorm: library type lookup failed",
			"library_id", libraryID, "err", typeErr)
		libraryType = access.LibraryTypeOther
	}
	denorm := metadata.CatalogDenormFrom(libraryType, relPath, row.Original, row.Override)

	err = s.db.WithContext(ctx).
		Model(&metadataModel{}).
		Where("library_id = ? AND rel_path = ?", libraryID, relPath).
		Updates(map[string]any{
			"search_document":       document,
			"search_fold_version":   metadata.SearchFoldVersion,
			"catalog_show_key":      denorm.ShowKey,
			"catalog_season":        denorm.Season,
			"catalog_episode":       denorm.Episode,
			"catalog_sort_title":    denorm.SortTitle,
			"catalog_year":          denorm.Year,
			"catalog_episode_title": denorm.EpisodeTitle,
			"catalog_display_name":  denorm.DisplayName,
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
		Select("library_id", "rel_path").
		Where(
			"catalog_sort_title = '' OR search_fold_version < ?",
			metadata.SearchFoldVersion,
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
				"library_id", key.LibraryID, "path", key.RelPath, "err", refreshErr)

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

// Search returns metadata rows matching all query tokens.
// tokens and rawQuery must already be folded with metadata.FoldSearchText
// (metadata.NormalizeSearchQuery does this).
func (s *Store) Search(
	ctx context.Context,
	libraryIDs []string,
	tokens []string,
	rawQuery string,
	limit, offset int,
) ([]metadata.SearchRow, int, error) {
	if len(libraryIDs) == 0 || len(tokens) == 0 {
		return nil, 0, nil
	}

	caps := s.searchCaps(ctx)

	base := s.db.WithContext(ctx).
		Model(&metadataModel{}).
		Where("library_id IN ?", libraryIDs).
		Scopes(activeMetadataFilter)

	for _, token := range tokens {
		base = base.Where(
			"search_document ILIKE ? ESCAPE '\\'",
			"%"+metadata.EscapeILIKEToken(token)+"%",
		)
	}

	var total int64
	err := base.Session(&gorm.Session{}).Count(&total).Error
	if err != nil {
		return nil, 0, fmt.Errorf("count search: %w", err)
	}

	query := base.Session(&gorm.Session{})
	if caps.pgTrgm && rawQuery != "" {
		query = query.Order(gorm.Expr("public.similarity(search_document, ?) DESC", rawQuery))
	} else {
		query = query.Order("rel_path ASC")
	}

	var models []metadataModel
	err = query.Limit(limit).Offset(offset).
		Select("library_id", "rel_path", "catalog_display_name", "catalog_show_key").
		Find(&models).Error
	if err != nil {
		return nil, 0, fmt.Errorf("search metadata: %w", err)
	}

	rows := make([]metadata.SearchRow, 0, len(models))
	for _, model := range models {
		rows = append(rows, metadata.SearchRow{
			LibraryID: model.LibraryID,
			RelPath:   model.RelPath,
			Title:     model.CatalogDisplayName,
			ShowKey:   model.CatalogShowKey,
		})
	}

	return rows, int(total), nil
}
