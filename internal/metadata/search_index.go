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
		WeightA: weightA(libraryType, effective, film.Title, series.Show),
		WeightB: joinFolded(derefString(effective.EpisodeTitle), basename, film.Title, series.Show, series.EpisodeTitle),
		WeightC: weightC(effective),
		WeightD: joinFolded(derefString(effective.Description), folderPath(relPath)),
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

func weightA(libraryType access.LibraryType, fields VideoFields, filmTitle, showName string) string {
	parts := []string{
		derefString(fields.Title),
		derefString(fields.SortTitle),
		derefString(fields.OriginalTitle),
		derefString(fields.Show),
	}
	if libraryType == access.LibraryTypeFilm {
		parts = append(parts, filmTitle)
	}
	if libraryType == access.LibraryTypeSeries {
		parts = append(parts, showName)
	}

	return joinFolded(parts...)
}

func weightC(fields VideoFields) string {
	parts := make([]string, 0, len(fields.Actors)+len(fields.Genres)+8) //nolint:mnd // people + facts
	parts = append(parts, fields.Actors...)
	parts = append(parts, fields.Directors...)
	parts = append(parts, fields.Writers...)
	parts = append(parts, fields.Producers...)
	parts = append(parts, fields.Genres...)
	parts = append(parts, fields.Tags...)
	parts = append(parts, derefString(fields.Studio))
	parts = append(parts, derefString(fields.IMDBID), derefString(fields.TMDBID))
	parts = append(parts, derefString(fields.TVDBID), derefString(fields.TvmazeID))
	if fields.Year != nil {
		parts = append(parts, strconv.Itoa(*fields.Year))
	}

	return joinFolded(parts...)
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
