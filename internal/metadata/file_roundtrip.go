package metadata

import (
	"maps"
	"slices"
	"strings"
)

type fileFieldOps struct {
	equal  func(VideoFields, VideoFields) bool
	assign func(*VideoFields, VideoFields)
}

func stringFieldOps(
	pick func(VideoFields) *string,
	set func(*VideoFields, *string),
) fileFieldOps {
	return fileFieldOps{
		equal: func(left, right VideoFields) bool {
			return sameTrimmedString(pick(left), pick(right))
		},
		assign: func(dst *VideoFields, src VideoFields) {
			set(dst, cloneStringPtr(pick(src)))
		},
	}
}

func intFieldOps(pick func(VideoFields) *int, set func(*VideoFields, *int)) fileFieldOps {
	return fileFieldOps{
		equal: func(left, right VideoFields) bool {
			return sameIntPtr(pick(left), pick(right))
		},
		assign: func(dst *VideoFields, src VideoFields) {
			set(dst, cloneIntPtr(pick(src)))
		},
	}
}

func sliceFieldOps(
	pick func(VideoFields) []string,
	set func(*VideoFields, []string),
) fileFieldOps {
	return fileFieldOps{
		equal: func(left, right VideoFields) bool {
			return sameStringSlice(pick(left), pick(right))
		},
		assign: func(dst *VideoFields, src VideoFields) {
			set(dst, cloneStringSlice(pick(src)))
		},
	}
}

// fileFieldOpsByKey compares and copies editable fields after a file remux.
// A key missing here is treated as not stored and kept in the DB override.
var fileFieldOpsByKey = map[string]fileFieldOps{
	fieldTitle: stringFieldOps(
		func(fields VideoFields) *string { return fields.Title },
		func(fields *VideoFields, value *string) { fields.Title = value },
	),
	fieldSortTitle: stringFieldOps(
		func(fields VideoFields) *string { return fields.SortTitle },
		func(fields *VideoFields, value *string) { fields.SortTitle = value },
	),
	fieldOriginalTitle: stringFieldOps(
		func(fields VideoFields) *string { return fields.OriginalTitle },
		func(fields *VideoFields, value *string) { fields.OriginalTitle = value },
	),
	fieldEpisodeTitle: stringFieldOps(
		func(fields VideoFields) *string { return fields.EpisodeTitle },
		func(fields *VideoFields, value *string) { fields.EpisodeTitle = value },
	),
	fieldShow: stringFieldOps(
		func(fields VideoFields) *string { return fields.Show },
		func(fields *VideoFields, value *string) { fields.Show = value },
	),
	fieldReleaseDate: stringFieldOps(
		func(fields VideoFields) *string { return fields.ReleaseDate },
		func(fields *VideoFields, value *string) { fields.ReleaseDate = value },
	),
	fieldDescription: stringFieldOps(
		func(fields VideoFields) *string { return fields.Description },
		func(fields *VideoFields, value *string) { fields.Description = value },
	),
	fieldStudio: stringFieldOps(
		func(fields VideoFields) *string { return fields.Studio },
		func(fields *VideoFields, value *string) { fields.Studio = value },
	),
	fieldComposer: stringFieldOps(
		func(fields VideoFields) *string { return fields.Composer },
		func(fields *VideoFields, value *string) { fields.Composer = value },
	),
	fieldLanguage: stringFieldOps(
		func(fields VideoFields) *string { return fields.Language },
		func(fields *VideoFields, value *string) { fields.Language = value },
	),
	fieldCountry: stringFieldOps(
		func(fields VideoFields) *string { return fields.Country },
		func(fields *VideoFields, value *string) { fields.Country = value },
	),
	fieldContentRating: stringFieldOps(
		func(fields VideoFields) *string { return fields.ContentRating },
		func(fields *VideoFields, value *string) { fields.ContentRating = value },
	),
	fieldIMDBID: stringFieldOps(
		func(fields VideoFields) *string { return fields.IMDBID },
		func(fields *VideoFields, value *string) { fields.IMDBID = value },
	),
	fieldTMDBID: stringFieldOps(
		func(fields VideoFields) *string { return fields.TMDBID },
		func(fields *VideoFields, value *string) { fields.TMDBID = value },
	),
	fieldTVDBID: stringFieldOps(
		func(fields VideoFields) *string { return fields.TVDBID },
		func(fields *VideoFields, value *string) { fields.TVDBID = value },
	),
	fieldTvmazeID: stringFieldOps(
		func(fields VideoFields) *string { return fields.TvmazeID },
		func(fields *VideoFields, value *string) { fields.TvmazeID = value },
	),
	fieldSeason: intFieldOps(
		func(fields VideoFields) *int { return fields.Season },
		func(fields *VideoFields, value *int) { fields.Season = value },
	),
	fieldEpisode: intFieldOps(
		func(fields VideoFields) *int { return fields.Episode },
		func(fields *VideoFields, value *int) { fields.Episode = value },
	),
	fieldYear: intFieldOps(
		func(fields VideoFields) *int { return fields.Year },
		func(fields *VideoFields, value *int) { fields.Year = value },
	),
	fieldGenres: sliceFieldOps(
		func(fields VideoFields) []string { return fields.Genres },
		func(fields *VideoFields, value []string) { fields.Genres = value },
	),
	fieldDirectors: sliceFieldOps(
		func(fields VideoFields) []string { return fields.Directors },
		func(fields *VideoFields, value []string) { fields.Directors = value },
	),
	fieldActors: sliceFieldOps(
		func(fields VideoFields) []string { return fields.Actors },
		func(fields *VideoFields, value []string) { fields.Actors = value },
	),
	fieldWriters: sliceFieldOps(
		func(fields VideoFields) []string { return fields.Writers },
		func(fields *VideoFields, value []string) { fields.Writers = value },
	),
	fieldProducers: sliceFieldOps(
		func(fields VideoFields) []string { return fields.Producers },
		func(fields *VideoFields, value []string) { fields.Producers = value },
	),
}

// retainUnstoredFileFields keeps patched values the container did not store
// and clears keys that came back on the re-probe.
func retainUnstoredFileFields(
	override StoredOverride,
	patch map[string]*jsonValue,
	intended, probed VideoFields,
) (StoredOverride, []string) {
	updated := StoredOverride{VideoFields: cloneFields(override.VideoFields)}
	roundTripped := make(map[string]*jsonValue)
	var libraryOnly []string

	for _, key := range slices.Sorted(maps.Keys(patch)) {
		value := patch[key]
		if !IsEditableField(key) || value == nil || value.IsNull() {
			continue
		}

		if fieldRoundTripped(key, intended, probed) {
			roundTripped[key] = value

			continue
		}

		assignFileField(&updated.VideoFields, key, intended)
		libraryOnly = append(libraryOnly, key)
	}

	if len(roundTripped) > 0 {
		updated = ClearOverrideKeys(updated, roundTripped)
	}

	if len(libraryOnly) == 0 {
		return updated, nil
	}

	return updated, libraryOnly
}

func fieldRoundTripped(key string, intended, probed VideoFields) bool {
	ops, ok := fileFieldOpsByKey[key]
	if !ok {
		return false
	}

	return ops.equal(intended, probed)
}

func assignFileField(dst *VideoFields, key string, src VideoFields) {
	ops, ok := fileFieldOpsByKey[key]
	if !ok {
		return
	}

	ops.assign(dst, src)
}

func sameTrimmedString(left, right *string) bool {
	return trimStringPtr(left) == trimStringPtr(right)
}

func trimStringPtr(value *string) string {
	if value == nil {
		return ""
	}

	return strings.TrimSpace(*value)
}

func sameIntPtr(left, right *int) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	return *left == *right
}

func sameStringSlice(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}

	for i := range left {
		if strings.TrimSpace(left[i]) != strings.TrimSpace(right[i]) {
			return false
		}
	}

	return true
}

func cloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}

	copied := *value

	return &copied
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}

	copied := *value

	return &copied
}
