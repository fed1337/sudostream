package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sudoStream/internal/metadata"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm/clause"
)

func (s *Store) loadLayers(
	ctx context.Context,
	libraryID, relPath string,
) ([]metadataLayerModel, error) {
	var layers []metadataLayerModel
	err := s.db.WithContext(ctx).
		Where("library_id = ? AND rel_path = ?", libraryID, relPath).
		Find(&layers).Error
	if err != nil {
		return nil, fmt.Errorf("list metadata layers: %w", err)
	}

	return layers, nil
}

func applyLayers(row *metadata.Row, layers []metadataLayerModel) error {
	for _, layer := range layers {
		switch {
		case layer.Source == metadata.SourceContainer:
			row.Scheme = layer.Scheme
			raw, err := decodeStringMap(layer.Raw)
			if err != nil {
				return err
			}
			row.ContainerRaw = raw
		case layer.Source == metadata.SourceUser:
			fields, err := decodeCanonicalVideo(layer.FieldsRaw)
			if err != nil {
				return err
			}
			row.Override = metadata.StoredOverride{VideoFields: fields}
		case strings.HasPrefix(layer.Source, "provider:"):
			fields, err := decodeCanonicalVideo(layer.FieldsRaw)
			if err != nil {
				return err
			}
			row.Provider = fields
			row.ProviderKey = layer.Source
		}
	}

	return nil
}

func (s *Store) upsertLayer(
	ctx context.Context,
	libraryID, relPath, source, scheme string,
	fields metadata.Canonical,
	raw map[string]string,
	observed time.Time,
) error {
	encodedFields, err := encodeFields(fields)
	if err != nil {
		return err
	}
	encodedRaw, err := encodeFields(raw)
	if err != nil {
		return err
	}
	if len(encodedRaw) == 0 || string(encodedRaw) == jsonNull {
		encodedRaw = datatypes.JSON([]byte("{}"))
	}

	model := metadataLayerModel{
		LibraryID:  libraryID,
		RelPath:    relPath,
		Source:     source,
		Scheme:     scheme,
		FieldsRaw:  encodedFields,
		Raw:        encodedRaw,
		ObservedAt: &observed,
	}
	err = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: columnLibraryID}, {Name: columnRelPath}, {Name: "source"}},
		DoUpdates: clause.Assignments(map[string]any{
			"scheme":      scheme,
			"fields":      encodedFields,
			"raw":         encodedRaw,
			"observed_at": observed,
		}),
	}).Create(&model).Error
	if err != nil {
		return fmt.Errorf("upsert metadata layer: %w", err)
	}

	return nil
}

func (s *Store) deleteLayers(ctx context.Context, libraryID, relPath string) error {
	err := s.db.WithContext(ctx).
		Where(
			"library_id = ? AND (rel_path = ? OR rel_path LIKE ?)",
			libraryID, relPath, relPath+"/%",
		).
		Delete(&metadataLayerModel{}).Error
	if err != nil {
		return fmt.Errorf("delete metadata layers: %w", err)
	}

	return nil
}

func decodeCanonicalVideo(raw []byte) (metadata.VideoFields, error) {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == jsonNull {
		return metadata.VideoFields{}, nil
	}
	var canon metadata.Canonical
	err := json.Unmarshal(raw, &canon)
	if err != nil {
		// Rows migrated from v1 JSON still decode as the flat document.
		return decodeFields(raw)
	}

	return metadata.VideoFromCanonical(canon), nil
}

func (s *Store) updateProviderLayer(
	ctx context.Context,
	libraryID, relPath string,
	override metadata.StoredOverride,
	updatedAt time.Time,
	overriddenBy string,
) error {
	err := s.ensureMetadataRow(ctx, libraryID, relPath)
	if err != nil {
		return err
	}
	err = s.upsertLayer(
		ctx,
		libraryID,
		relPath,
		overriddenBy,
		strings.TrimPrefix(overriddenBy, "provider:"),
		metadata.CanonicalFromVideo(override.VideoFields),
		nil,
		updatedAt,
	)
	if err != nil {
		return err
	}

	var current metadataModel
	err = s.db.WithContext(ctx).
		Where("library_id = ? AND rel_path = ?", libraryID, relPath).
		First(&current).Error
	if err != nil {
		return fmt.Errorf("load metadata for provider layer: %w", err)
	}
	if current.OverriddenBy != nil && strings.HasPrefix(*current.OverriddenBy, "user:") {
		return s.refreshSearchDocument(ctx, libraryID, relPath)
	}

	err = s.db.WithContext(ctx).
		Model(&metadataModel{}).
		Where("library_id = ? AND rel_path = ?", libraryID, relPath).
		Updates(map[string]any{
			"overridden_by":       overriddenBy,
			"override_updated_at": updatedAt,
		}).Error
	if err != nil {
		return fmt.Errorf("stamp provider metadata: %w", err)
	}

	return s.refreshSearchDocument(ctx, libraryID, relPath)
}

func (s *Store) ensureMetadataRow(ctx context.Context, libraryID, relPath string) error {
	empty, err := encodeFields(nil)
	if err != nil {
		return err
	}
	model := metadataModel{
		LibraryID:       libraryID,
		RelPath:         relPath,
		OriginalRaw:     empty,
		OverrideRaw:     empty,
		EffectiveRaw:    empty,
		FieldSourcesRaw: empty,
	}
	err = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: columnLibraryID}, {Name: columnRelPath}},
		DoNothing: true,
	}).Create(&model).Error
	if err != nil {
		return fmt.Errorf("ensure metadata row: %w", err)
	}

	return nil
}

func decodeStringMap(raw []byte) (map[string]string, error) {
	if len(raw) == 0 || string(raw) == "{}" || string(raw) == jsonNull {
		return map[string]string{}, nil
	}
	var decoded map[string]string
	err := json.Unmarshal(raw, &decoded)
	if err != nil {
		return nil, fmt.Errorf("decode layer raw: %w", err)
	}

	return decoded, nil
}
