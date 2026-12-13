package postgres

import (
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/datatypes"
)

const (
	columnLibraryID        = "library_id"
	columnRelPath          = "rel_path"
	columnIdentityConflict = "identity_conflict"
	jsonNull               = "null"
)

type metadataModel struct {
	LibraryID           string         `gorm:"column:library_id;primaryKey;type:uuid"`
	RelPath             string         `gorm:"column:rel_path;primaryKey"`
	OriginalRaw         datatypes.JSON `gorm:"column:original_fields"`
	OverrideRaw         datatypes.JSON `gorm:"column:override_fields"`
	FileMtime           *time.Time     `gorm:"column:file_mtime"`
	FileSize            *int64         `gorm:"column:file_size"`
	ProbedAt            *time.Time     `gorm:"column:probed_at"`
	OverrideAt          *time.Time     `gorm:"column:override_updated_at"`
	OverriddenBy        *string        `gorm:"column:overridden_by"`
	SearchDocument      string         `gorm:"column:search_document"`
	SearchFoldVersion   int            `gorm:"column:search_fold_version"`
	SearchTitle         string         `gorm:"column:search_title"`
	SearchKind          string         `gorm:"column:search_kind"`
	IndexedAt           *time.Time     `gorm:"column:indexed_at"`
	CatalogShowKey      string         `gorm:"column:catalog_show_key"`
	CatalogSeason       *int           `gorm:"column:catalog_season"`
	CatalogEpisode      *int           `gorm:"column:catalog_episode"`
	CatalogSortTitle    string         `gorm:"column:catalog_sort_title"`
	CatalogYear         *int           `gorm:"column:catalog_year"`
	CatalogEpisodeTitle string         `gorm:"column:catalog_episode_title"`
	CatalogDisplayName  string         `gorm:"column:catalog_display_name"`
	EffectiveRaw        datatypes.JSON `gorm:"column:effective_fields"`
	FieldSourcesRaw     datatypes.JSON `gorm:"column:field_sources"`
	IdentityConflict    bool           `gorm:"column:identity_conflict"`
	TrashedAt           *time.Time     `gorm:"column:trashed_at"`
}

type metadataLayerModel struct {
	LibraryID  string         `gorm:"column:library_id;primaryKey;type:uuid"`
	RelPath    string         `gorm:"column:rel_path;primaryKey"`
	Source     string         `gorm:"column:source;primaryKey"`
	Scheme     string         `gorm:"column:scheme"`
	FieldsRaw  datatypes.JSON `gorm:"column:fields"`
	Raw        datatypes.JSON `gorm:"column:raw"`
	ObservedAt *time.Time     `gorm:"column:observed_at"`
}

func (metadataLayerModel) TableName() string {
	return "media_metadata_layers"
}

func (metadataModel) TableName() string {
	return "media_metadata"
}

func encodeFields(raw any) (datatypes.JSON, error) {
	if raw == nil {
		return datatypes.JSON([]byte("{}")), nil
	}

	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("marshal json fields: %w", err)
	}

	return datatypes.JSON(encoded), nil
}
