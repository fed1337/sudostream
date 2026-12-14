package metadata

import (
	"path/filepath"
	"strconv"
	"strings"
	"sudoStream/internal/access"
	"unicode"
)

const (
	// SearchKindSeriesEpisode is an episode file that belongs to a show.
	SearchKindSeriesEpisode = "series_episode"
	// SearchKindFilm is a film-library video.
	SearchKindFilm = "film"
	// SearchKindVideo is any other indexed video.
	SearchKindVideo = "video"
)

// SearchIndex is the weighted text written into search_tsv / search_title.
// Strings are already folded. Comment is not included.
type SearchIndex struct {
	Title        string
	Kind         string
	WeightA      string
	WeightB      string
	WeightC      string
	WeightD      string
	EpisodeTitle string
	EpisodeBody  string
}

// BuildSearchIndex weights effective fields for the simple text search config.
// A is title identity, B is episode title and filename, C is people and facts,
// D is description and the folder path. Episode title and description also feed
// a separate episode vector so a show-name match can stay grouped.
func BuildSearchIndex(
	libraryType access.LibraryType,
	relPath string,
	original VideoFields,
	override VideoFields,
) SearchIndex {
	effective := EffectiveFields(libraryType, relPath, original, StoredOverride{VideoFields: override})
	denorm := CatalogDenormFrom(libraryType, relPath, original, StoredOverride{VideoFields: override})
	basename := strings.TrimSuffix(filepath.Base(relPath), filepath.Ext(relPath))
	film := ParseFilmIdentity(relPath)
	series := ParseSeriesIdentity(relPath)

	index := SearchIndex{
		Kind:    SearchKindVideo,
		Title:   FoldSearchText(basename),
		WeightA: joinFolded(weightedFields(effective, searchWeightA), filmIdentity(libraryType, film.Title, series.Show)),
		WeightB: joinFolded(weightedFields(effective, searchWeightB), basename, film.Title, series.Show, series.EpisodeTitle),
		WeightC: weightedFields(effective, searchWeightC),
		WeightD: joinFolded(weightedFields(effective, searchWeightD), folderPath(relPath)),
	}
	if libraryType == access.LibraryTypeFilm {
		index.Kind = SearchKindFilm
		index.Title = FoldSearchText(denorm.SortTitle)
	}
	if libraryType == access.LibraryTypeSeries && denorm.ShowKey != "" {
		index.Kind = SearchKindSeriesEpisode
		index.Title = FoldSearchText(denorm.SortTitle)
		index.EpisodeTitle = FoldSearchText(firstNonEmpty(derefString(effective.EpisodeTitle), series.EpisodeTitle))
		index.EpisodeBody = FoldSearchText(derefString(effective.Description))
	}

	return index
}

func filmIdentity(libraryType access.LibraryType, filmTitle, showName string) string {
	switch libraryType {
	case access.LibraryTypeFilm:
		return filmTitle
	case access.LibraryTypeSeries:
		return showName
	case access.LibraryTypeMusic, access.LibraryTypePhotos, access.LibraryTypeOther:
		return ""
	default:
		return ""
	}
}

func weightedFields(fields VideoFields, weight string) string {
	present := CanonicalFromVideo(fields).present()
	parts := make([]string, 0, len(present))
	for _, field := range Registry() {
		if field.Weight != weight {
			continue
		}
		parts = append(parts, flattenSearch(present[field.Key])...)
	}

	return joinFolded(parts...)
}

func flattenSearch(value any) []string {
	switch typed := value.(type) {
	case string:
		return []string{typed}
	case float64:
		return []string{strconv.FormatInt(int64(typed), 10)}
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, flattenSearch(item)...)
		}

		return out
	case map[string]any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			out = append(out, flattenSearch(item)...)
		}

		return out
	default:
		return nil
	}
}

func folderPath(relPath string) string {
	folder := filepath.ToSlash(filepath.Dir(relPath))
	if folder == "." || folder == "/" {
		return ""
	}

	return folder
}

func joinFolded(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		folded := normalizeSearchText(part)
		if folded != "" {
			out = append(out, folded)
		}
	}

	return strings.Join(out, " ")
}

// SearchTSQuery builds a prefix tsquery for the simple text config.
// Tokens must already be folded query tokens (NormalizeSearchQuery).
func SearchTSQuery(tokens []string) string {
	parts := make([]string, 0, len(tokens))
	for _, token := range tokens {
		safe := tsToken(token)
		if safe == "" {
			continue
		}
		parts = append(parts, safe+":*")
	}

	return strings.Join(parts, " & ")
}

func tsToken(token string) string {
	var builder strings.Builder
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}

	return builder.String()
}
