package metadata

import (
	"slices"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
)

func baseHit(
	match SearchMatch,
	byID map[string]access.Library,
	terms []string,
	kind, title, field string,
) SearchHit {
	library := byID[match.LibraryID]
	slug := library.Slug
	if slug == "" {
		slug = library.RelPath
	}
	hit := SearchHit{
		Path:            match.RelPath,
		Title:           strings.TrimSpace(title),
		LibrarySlug:     slug,
		LibraryType:     library.Type,
		Kind:            kind,
		MatchField:      field,
		MatchedTerms:    append([]string(nil), terms...),
		FileType:        SearchFileTypeVideo,
		Year:            match.Year,
		Season:          match.Season,
		Episode:         match.Episode,
		DurationSeconds: match.DurationSeconds,
		Snippet:         strings.TrimSpace(match.Snippet),
	}
	if hit.Path != "" {
		hit.PosterURL = "/api/thumbnail/" + mediafs.EscapePathSegments(hit.Path)
	}
	if library.Type == access.LibraryTypeSeries {
		hit.ShowKey = match.ShowKey
	}

	return hit
}

func rankedFrom(hit SearchHit, match SearchMatch, score float64) rankedHit {
	return rankedHit{
		hit:       hit,
		score:     score,
		indexed:   match.IndexedAt.UnixNano(),
		sortTitle: FoldSearchText(hit.Title),
		libraryID: match.LibraryID,
	}
}

func kindFacets(
	matches []SearchMatch,
	showKey string,
	allow map[string]struct{},
	byID map[string]access.Library,
	terms []string,
) []SearchFacetCount {
	kinds := []string{SearchHitAll, SearchHitSeries, SearchHitEpisode, SearchHitFilm, SearchHitFile}
	counts := make([]SearchFacetCount, 0, len(kinds))
	for _, kind := range kinds {
		use := kind
		if showKey != "" && kind == SearchHitAll {
			use = SearchHitEpisode
		}
		total := len(hitsFor(matches, use, showKey, allow, byID, terms))
		if total == 0 {
			continue
		}
		counts = append(counts, SearchFacetCount{Value: kind, Count: total})
	}

	return counts
}

func librarySlug(hit rankedHit) string {
	return hit.hit.LibrarySlug
}

func libraryTypeOf(hit rankedHit) string {
	return string(hit.hit.LibraryType)
}

func countFacet(rows []rankedHit, value func(rankedHit) string) []SearchFacetCount {
	counts := make(map[string]int)
	for _, row := range rows {
		key := value(row)
		if key == "" {
			continue
		}
		counts[key]++
	}
	out := make([]SearchFacetCount, 0, len(counts))
	for key, count := range counts {
		if count == 0 {
			continue
		}
		out = append(out, SearchFacetCount{Value: key, Count: count})
	}
	slices.SortFunc(out, func(left, right SearchFacetCount) int {
		if left.Count != right.Count {
			return right.Count - left.Count
		}

		return strings.Compare(left.Value, right.Value)
	})

	return out
}

func videoFacet(total int) []SearchFacetCount {
	if total == 0 {
		return nil
	}

	return []SearchFacetCount{{Value: SearchFileTypeVideo, Count: total}}
}

func sliceRanked(rows []rankedHit, limit, offset int) []SearchHit {
	opts := mediafs.NormalizePageOpts(mediafs.PageOpts{Limit: limit, Offset: offset})
	if opts.Offset >= len(rows) {
		return []SearchHit{}
	}
	end := min(opts.Offset+opts.Limit, len(rows))
	hits := make([]SearchHit, 0, end-opts.Offset)
	for _, row := range rows[opts.Offset:end] {
		hits = append(hits, row.hit)
	}

	return hits
}

func sortRanked(rows []rankedHit, sort string) {
	slices.SortStableFunc(rows, func(left, right rankedHit) int {
		return compareRanked(left, right, sort)
	})
}

func compareRanked(left, right rankedHit, sort string) int {
	switch sort {
	case SearchSortTitle:
		return compareTitle(left, right)
	case SearchSortYear:
		return compareYear(left, right)
	case SearchSortAdded:
		return compareAdded(left, right)
	case SearchSortDuration:
		return compareDuration(left, right)
	default:
		if left.score != right.score {
			if left.score > right.score {
				return -1
			}

			return 1
		}
		if rank := kindRank(left.hit.Kind) - kindRank(right.hit.Kind); rank != 0 {
			return rank
		}

		return compareTitle(left, right)
	}
}

func compareTitle(left, right rankedHit) int {
	if cmp := strings.Compare(left.sortTitle, right.sortTitle); cmp != 0 {
		return cmp
	}

	return strings.Compare(left.hit.Path, right.hit.Path)
}

func compareYear(left, right rankedHit) int {
	leftYear, leftOK := yearValue(left.hit.Year)
	rightYear, rightOK := yearValue(right.hit.Year)
	if leftOK != rightOK {
		if leftOK {
			return -1
		}

		return 1
	}
	if leftOK && leftYear != rightYear {
		return rightYear - leftYear
	}

	return compareTitle(left, right)
}

func yearValue(year *int) (int, bool) {
	if year == nil {
		return 0, false
	}

	return *year, true
}

func compareAdded(left, right rankedHit) int {
	if left.indexed != right.indexed {
		if left.indexed > right.indexed {
			return -1
		}

		return 1
	}

	return compareTitle(left, right)
}

func compareDuration(left, right rankedHit) int {
	leftDuration, leftOK := durationValue(left.hit.DurationSeconds)
	rightDuration, rightOK := durationValue(right.hit.DurationSeconds)
	if leftOK != rightOK {
		if leftOK {
			return -1
		}

		return 1
	}
	if leftOK && leftDuration != rightDuration {
		if leftDuration > rightDuration {
			return -1
		}

		return 1
	}

	return compareTitle(left, right)
}

func durationValue(duration *float64) (float64, bool) {
	if duration == nil {
		return 0, false
	}

	return *duration, true
}

const (
	searchRankSeries  = 0
	searchRankFilm    = 1
	searchRankFile    = 2
	searchRankEpisode = 3
)

func kindRank(kind string) int {
	switch kind {
	case SearchHitSeries:
		return searchRankSeries
	case SearchHitFilm:
		return searchRankFilm
	case SearchHitFile:
		return searchRankFile
	default:
		return searchRankEpisode
	}
}
