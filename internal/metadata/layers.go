package metadata

import (
	"encoding/json"
	"slices"
	"strings"
	"sudoStream/internal/access"
)

const (
	// SourceContainer is the probed file.
	SourceContainer = "container"
	// SourceFilename is the path parse written at scan time.
	SourceFilename = "filename"
	// SourceNFO is the sidecar layer. It stays empty until NFO reading is enabled.
	SourceNFO = "sidecar:nfo"
	// SourceUser is a per-field user edit.
	SourceUser = "user"
)

// Layer is one source document.
type Layer struct {
	Source string
	Fields Canonical
}

// Resolved is the precedence merge of every layer for one file.
type Resolved struct {
	Video    VideoFields
	Fields   Canonical
	Sources  map[string]string
	Conflict bool
}

// SplitRowLayers separates the user document from the provider document.
// A legacy row stores whichever actor last wrote into override_fields.
func SplitRowLayers(row Row) (VideoFields, VideoFields, string) {
	if IsUserOverridden(row.OverriddenBy) {
		return row.Override.VideoFields, row.Provider, row.ProviderKey
	}
	if row.ProviderKey != "" || !videoEmpty(row.Provider) {
		return VideoFields{}, row.Provider, row.ProviderKey
	}
	if row.OverriddenBy != nil && strings.HasPrefix(*row.OverriddenBy, overriddenByProviderPrefix) {
		return VideoFields{}, row.Override.VideoFields, *row.OverriddenBy
	}

	return row.Override.VideoFields, VideoFields{}, ""
}

// ResolveFields merges filename, container, provider, and user layers.
// Lists come entirely from the winning layer. Filename never overrides a tag.
func ResolveFields(
	libraryType access.LibraryType,
	relPath string,
	original VideoFields,
	user VideoFields,
	provider VideoFields,
	providerSource string,
) Resolved {
	layers := make([]Layer, 0, 4) //nolint:mnd // filename, container, provider, user
	if filename := FilenameCanonical(libraryType, relPath); !canonicalEmpty(filename) {
		layers = append(layers, Layer{Source: SourceFilename, Fields: filename})
	}
	if container := CanonicalFromVideo(original); !canonicalEmpty(container) {
		layers = append(layers, Layer{Source: SourceContainer, Fields: container})
	}
	if !videoEmpty(provider) {
		source := providerSource
		if source == "" {
			source = overriddenByProviderPrefix
		}
		layers = append(layers, Layer{Source: source, Fields: CanonicalFromVideo(provider)})
	}
	if !videoEmpty(user) {
		layers = append(layers, Layer{Source: SourceUser, Fields: CanonicalFromVideo(user)})
	}

	merged, sources := MergeLayers(layers)

	return Resolved{
		Video:    VideoFromCanonical(merged),
		Fields:   merged,
		Sources:  sources,
		Conflict: identityConflict(layers),
	}
}

// MergeLayers overlays canonical documents. Higher precedence wins per key.
func MergeLayers(layers []Layer) (Canonical, map[string]string) {
	ordered := slices.Clone(layers)
	slices.SortStableFunc(ordered, func(left, right Layer) int {
		return sourceRank(left.Source) - sourceRank(right.Source)
	})

	acc := map[string]any{}
	sources := map[string]string{}
	for _, layer := range ordered {
		for key, value := range layer.Fields.present() {
			if blankJSON(value) {
				continue
			}
			acc[key] = value
			sources[key] = layer.Source
		}
	}

	merged := canonicalFromMap(acc)
	merged.SchemaVersion = canonicalSchemaVersion

	return merged, sources
}

const (
	rankFilename  = 1
	rankContainer = 2
	rankNFO       = 3
	rankProvider  = 4
	rankUser      = 5
)

func sourceRank(source string) int {
	switch {
	case source == SourceFilename:
		return rankFilename
	case source == SourceContainer:
		return rankContainer
	case source == SourceNFO:
		return rankNFO
	case strings.HasPrefix(source, overriddenByProviderPrefix):
		return rankProvider
	case source == SourceUser:
		return rankUser
	default:
		return 0
	}
}

func identityConflict(layers []Layer) bool {
	var file, name Canonical
	var haveFile, haveName bool
	for _, layer := range layers {
		switch layer.Source {
		case SourceContainer:
			file = layer.Fields
			haveFile = true
		case SourceFilename:
			name = layer.Fields
			haveName = true
		}
	}
	if !haveFile || !haveName {
		return false
	}

	return intsDiffer(file.Season, name.Season) || intsDiffer(file.Episode, name.Episode)
}

func intsDiffer(left, right *int) bool {
	return left != nil && right != nil && *left != *right
}

func (c Canonical) present() map[string]any {
	encoded, err := json.Marshal(c)
	if err != nil {
		return nil
	}
	var decoded map[string]any
	if json.Unmarshal(encoded, &decoded) != nil {
		return nil
	}
	delete(decoded, "schema_version")
	for key, value := range decoded {
		if blankJSON(value) {
			delete(decoded, key)
		}
	}

	return decoded
}

func canonicalFromMap(values map[string]any) Canonical {
	if len(values) == 0 {
		return Canonical{}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return Canonical{}
	}
	var canon Canonical
	if json.Unmarshal(encoded, &canon) != nil {
		return Canonical{}
	}

	return canon
}

func canonicalEmpty(canon Canonical) bool {
	return len(canon.present()) == 0
}

func videoEmpty(fields VideoFields) bool {
	return canonicalEmpty(CanonicalFromVideo(fields))
}

func blankJSON(value any) bool {
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return false
	}
}
