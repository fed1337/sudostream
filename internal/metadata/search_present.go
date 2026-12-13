package metadata

import (
	"strings"
	"sudoStream/internal/access"
)

type rankedHit struct {
	hit       SearchHit
	score     float64
	indexed   int64
	sortTitle string
	libraryID string
}

// PresentSearch groups flat matches into series, films, files, and episode rows.
func PresentSearch(matches []SearchMatch, libraries []access.Library, view SearchOptions, terms []string) SearchPage {
	byID := make(map[string]access.Library, len(libraries))
	for _, library := range libraries {
		byID[library.ID] = library
	}
	matches = visibleMatches(matches, byID)

	hitAllow := libraryAllow(libraries, view.LibrarySlugs, view.LibraryType)
	kind := resultKind(view.Kind, view.ShowKey)
	page := hitsFor(matches, kind, view.ShowKey, hitAllow, byID, terms)
	sortRanked(page, view.Sort)
	libraryRows := hitsFor(
		matches, kind, view.ShowKey,
		libraryAllow(libraries, nil, view.LibraryType), byID, terms,
	)
	typeRows := hitsFor(
		matches, kind, view.ShowKey,
		libraryAllow(libraries, view.LibrarySlugs, ""), byID, terms,
	)

	facets := SearchFacets{
		Kind:        kindFacets(matches, view.ShowKey, hitAllow, byID, terms),
		Library:     countFacet(libraryRows, librarySlug),
		LibraryType: countFacet(typeRows, libraryTypeOf),
		FileType:    videoFacet(len(page)),
	}

	return SearchPage{
		Hits:   sliceRanked(page, view.Limit, view.Offset),
		Total:  len(page),
		Facets: facets,
	}
}

func resultKind(kind, showKey string) string {
	if showKey != "" && (kind == "" || kind == SearchHitAll) {
		return SearchHitEpisode
	}
	if kind == "" {
		return SearchHitAll
	}

	return kind
}

func visibleMatches(matches []SearchMatch, byID map[string]access.Library) []SearchMatch {
	out := make([]SearchMatch, 0, len(matches))
	for _, match := range matches {
		if _, ok := byID[match.LibraryID]; !ok {
			continue
		}
		if access.IsHiddenRelPath(match.RelPath) {
			continue
		}
		out = append(out, match)
	}

	return out
}

func libraryAllow(libraries []access.Library, slugs []string, libraryType string) map[string]struct{} {
	wanted := make(map[string]struct{}, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug != "" {
			wanted[slug] = struct{}{}
		}
	}

	allow := make(map[string]struct{}, len(libraries))
	for _, library := range libraries {
		if len(wanted) > 0 {
			if _, ok := wanted[library.Slug]; !ok {
				continue
			}
		}
		if libraryType != "" && string(library.Type) != libraryType {
			continue
		}
		allow[library.ID] = struct{}{}
	}

	return allow
}

func hitsFor(
	matches []SearchMatch,
	kind, showKey string,
	allow map[string]struct{},
	byID map[string]access.Library,
	terms []string,
) []rankedHit {
	filtered := filterMatches(matches, showKey, allow)
	switch kind {
	case SearchHitSeries:
		return seriesGroups(filtered, byID, terms)
	case SearchHitEpisode:
		return episodeRows(filtered, byID, terms, false)
	case SearchHitFilm:
		return mediaRows(filtered, byID, terms, SearchKindFilm)
	case SearchHitFile:
		return mediaRows(filtered, byID, terms, SearchKindVideo)
	default:
		rows := seriesGroups(filtered, byID, terms)
		rows = append(rows, episodeRows(filtered, byID, terms, true)...)
		rows = append(rows, mediaRows(filtered, byID, terms, SearchKindFilm)...)
		rows = append(rows, mediaRows(filtered, byID, terms, SearchKindVideo)...)

		return rows
	}
}

func filterMatches(matches []SearchMatch, showKey string, allow map[string]struct{}) []SearchMatch {
	out := make([]SearchMatch, 0, len(matches))
	for _, match := range matches {
		if _, ok := allow[match.LibraryID]; !ok {
			continue
		}
		if showKey != "" && match.ShowKey != showKey {
			continue
		}
		out = append(out, match)
	}

	return out
}

func seriesGroups(matches []SearchMatch, byID map[string]access.Library, terms []string) []rankedHit {
	type acc struct {
		best  SearchMatch
		count int
	}
	groups := make(map[string]*acc)
	order := make([]string, 0)
	for _, match := range matches {
		if !isSeriesEpisode(match) {
			continue
		}
		key := match.LibraryID + "\x00" + match.ShowKey
		group, ok := groups[key]
		if !ok {
			groups[key] = &acc{best: match, count: 1}
			order = append(order, key)

			continue
		}
		group.count++
		if betterMatch(match, group.best) {
			group.best = match
		}
	}

	rows := make([]rankedHit, 0, len(order))
	for _, key := range order {
		group := groups[key]
		title := group.best.ShowTitle
		if strings.TrimSpace(title) == "" {
			title = group.best.DisplayName
		}
		hit := baseHit(group.best, byID, terms, SearchHitSeries, title, SearchFieldTitle)
		hit.MatchCount = group.count
		hit.Season = nil
		hit.Episode = nil
		hit.DurationSeconds = nil
		hit.Snippet = ""
		rows = append(rows, rankedHit{
			hit:       hit,
			score:     group.best.Score,
			indexed:   group.best.IndexedAt.UnixNano(),
			sortTitle: FoldSearchText(title),
			libraryID: group.best.LibraryID,
		})
	}

	return rows
}

func betterMatch(next, best SearchMatch) bool {
	if next.Score != best.Score {
		return next.Score > best.Score
	}

	return next.RelPath < best.RelPath
}

func episodeRows(matches []SearchMatch, byID map[string]access.Library, terms []string, specificOnly bool) []rankedHit {
	rows := make([]rankedHit, 0)
	for _, match := range matches {
		if !isSeriesEpisode(match) {
			continue
		}
		if specificOnly && match.EpisodeScore <= 0 {
			continue
		}
		field := SearchFieldTitle
		score := match.Score
		if match.EpisodeScore > 0 {
			field = episodeField(terms, match.EpisodeTitle)
			if specificOnly {
				score = match.EpisodeScore
			}
		}
		title := match.DisplayName
		if strings.TrimSpace(title) == "" {
			title = match.EpisodeTitle
		}
		hit := baseHit(match, byID, terms, SearchHitEpisode, title, field)
		hit.MatchCount = 1
		if field == SearchFieldTitle {
			hit.Snippet = ""
		}
		rows = append(rows, rankedFrom(hit, match, score))
	}

	return rows
}

func mediaRows(matches []SearchMatch, byID map[string]access.Library, terms []string, searchKind string) []rankedHit {
	kind := SearchHitFile
	field := SearchFieldFilename
	if searchKind == SearchKindFilm {
		kind = SearchHitFilm
		field = SearchFieldTitle
	}

	rows := make([]rankedHit, 0)
	for _, match := range matches {
		if match.SearchKind != searchKind {
			continue
		}
		if searchKind == SearchKindVideo && isSeriesEpisode(match) {
			continue
		}
		title := match.DisplayName
		if strings.TrimSpace(title) == "" {
			title = match.ShowTitle
		}
		hit := baseHit(match, byID, terms, kind, title, field)
		hit.MatchCount = 1
		hit.Snippet = ""
		if kind == SearchHitFile {
			hit.ShowKey = ""
		}
		rows = append(rows, rankedFrom(hit, match, match.Score))
	}

	return rows
}

func isSeriesEpisode(match SearchMatch) bool {
	return match.SearchKind == SearchKindSeriesEpisode && match.ShowKey != ""
}

func episodeField(terms []string, episodeTitle string) string {
	folded := FoldSearchText(episodeTitle)
	for _, term := range terms {
		if term != "" && strings.Contains(folded, term) {
			return SearchFieldEpisodeTitle
		}
	}

	return SearchFieldDescription
}
