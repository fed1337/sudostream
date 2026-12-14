package metadata

import (
	"encoding/json"
	"path"
	"strings"
)

const (
	schemaTypeString = "string"
	schemaTypeInt    = "int"
	schemaTypeList   = "list"
	schemaTypeDate   = "date"

	schemaGroupDetails = "details"
	schemaGroupPeople  = "people"
	schemaGroupMedia   = "media"

	fieldComment  = "comment"
	fieldSynopsis = "synopsis"
	fieldKeywords = "keywords"
	fieldNetwork  = "network"
)

// SchemaField is one registry row for the metadata dialog.
type SchemaField struct {
	Key      string   `json:"key"`
	Type     string   `json:"type"`
	Group    string   `json:"group"`
	Editable bool     `json:"editable"`
	Writable []string `json:"writable,omitempty"`
}

// Schema is the dialog field list: types, groups, and which containers can store the key.
func Schema() []SchemaField {
	fields := []SchemaField{
		{Key: fieldTitle, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldSortTitle, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldOriginalTitle, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldShow, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldSeason, Type: schemaTypeInt, Group: schemaGroupDetails, Editable: true},
		{Key: fieldEpisode, Type: schemaTypeInt, Group: schemaGroupDetails, Editable: true},
		{Key: fieldEpisodeTitle, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldYear, Type: schemaTypeInt, Group: schemaGroupDetails, Editable: true},
		{Key: fieldReleaseDate, Type: schemaTypeDate, Group: schemaGroupDetails, Editable: true},
		{Key: fieldDescription, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldGenres, Type: schemaTypeList, Group: schemaGroupDetails, Editable: true},
		{Key: fieldStudio, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldComposer, Type: schemaTypeString, Group: schemaGroupPeople, Editable: true},
		{Key: fieldLanguage, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldCountry, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldContentRating, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldIMDBID, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldTMDBID, Type: schemaTypeString, Group: schemaGroupDetails, Editable: true},
		{Key: fieldActors, Type: schemaTypeList, Group: schemaGroupPeople, Editable: true},
		{Key: fieldDirectors, Type: schemaTypeList, Group: schemaGroupPeople, Editable: true},
		{Key: fieldWriters, Type: schemaTypeList, Group: schemaGroupPeople, Editable: true},
		{Key: fieldProducers, Type: schemaTypeList, Group: schemaGroupPeople, Editable: true},
		{Key: fieldDurationSecs, Type: schemaTypeString, Group: schemaGroupMedia},
		{Key: fieldVideoCodec, Type: schemaTypeString, Group: schemaGroupMedia},
		{Key: fieldAudioCodec, Type: schemaTypeString, Group: schemaGroupMedia},
		{Key: fieldComment, Type: schemaTypeString, Group: schemaGroupDetails},
	}
	for index := range fields {
		fields[index].Writable = writableSchemes(fields[index].Key)
	}

	return fields
}

// WritableKeys reports which canonical keys the container can store.
// An empty scheme uses the ffmpeg simple-tag set.
func WritableKeys(scheme string) map[string]bool {
	keys := writableForScheme(scheme)
	out := make(map[string]bool, len(keys))
	for _, key := range keys {
		out[key] = true
	}

	return out
}

// DifferingFileValues returns container values that are not the effective value.
// Matching keys are omitted so the dialog shows a single line.
func DifferingFileValues(container, effective VideoFields) map[string]any {
	file := CanonicalFromVideo(container).present()
	shown := CanonicalFromVideo(effective).present()
	if len(file) == 0 {
		return nil
	}

	out := map[string]any{}
	for key, fileValue := range file {
		shownValue, ok := shown[key]
		if ok && jsonSame(fileValue, shownValue) {
			continue
		}
		out[key] = fileValue
	}
	if len(out) == 0 {
		return nil
	}

	return out
}

func jsonSame(left, right any) bool {
	leftRaw, leftErr := json.Marshal(left)
	rightRaw, rightErr := json.Marshal(right)

	return leftErr == nil && rightErr == nil && string(leftRaw) == string(rightRaw)
}

// fileWritableKeys is WritableKeys for one file. The ffmpeg mov muxer keeps
// only the QuickTime user-data strings, so .mov stores fewer keys than .mp4.
func fileWritableKeys(scheme, relPath string) map[string]bool {
	if strings.EqualFold(path.Ext(relPath), ".mov") {
		return map[string]bool{fieldTitle: true, fieldComment: true, fieldGenres: true, fieldReleaseDate: true}
	}

	return WritableKeys(scheme)
}

func writableSchemes(key string) []string {
	schemes := []string{SchemeMatroska, SchemeGeneric, SchemeOgg, SchemeMP4, SchemeQuickTime, SchemeAVI}
	out := make([]string, 0, len(schemes))
	for _, scheme := range schemes {
		if WritableKeys(scheme)[key] {
			out = append(out, scheme)
		}
	}

	return out
}

func writableForScheme(scheme string) []string {
	switch scheme {
	case SchemeMP4, SchemeQuickTime:
		return []string{
			fieldTitle, fieldComment, fieldGenres, fieldDescription, fieldSynopsis, fieldShow,
			fieldEpisode, fieldSeason, fieldNetwork, fieldKeywords, fieldReleaseDate, fieldComposer,
		}
	case SchemeAVI:
		return []string{fieldTitle, fieldComment, fieldGenres, fieldReleaseDate, fieldLanguage}
	case SchemeMPEGTS, SchemeASF:
		return nil
	default:
		return []string{
			fieldTitle, fieldSortTitle, fieldOriginalTitle, fieldEpisodeTitle, fieldShow,
			fieldSeason, fieldEpisode, fieldYear, fieldReleaseDate, fieldDescription,
			fieldGenres, fieldDirectors, fieldActors, fieldWriters, fieldProducers,
			fieldStudio, fieldComposer, fieldLanguage, fieldCountry, fieldContentRating,
			fieldIMDBID, fieldTMDBID,
		}
	}
}
