package metadata

import (
	"context"
	"fmt"
	"sort"
	"sudoStream/internal/access"
)

func (s *Service) addStreamFacets(
	ctx context.Context,
	facets *SearchFacets,
	query SearchQuery,
	matches []SearchMatch,
	libraries []access.Library,
	opts SearchOptions,
) error {
	err := s.fillStreamFacet(ctx, facets, query, matches, libraries, opts, true)
	if err != nil {
		return err
	}

	return s.fillStreamFacet(ctx, facets, query, matches, libraries, opts, false)
}

func (s *Service) fillStreamFacet(
	ctx context.Context,
	facets *SearchFacets,
	query SearchQuery,
	matches []SearchMatch,
	libraries []access.Library,
	opts SearchOptions,
	hdr bool,
) error {
	filtered := query
	rows := matches
	selected := filtered.Filters.SubtitleLangs
	if hdr {
		selected = filtered.Filters.HDR
		filtered.Filters.HDR = nil
	} else {
		filtered.Filters.SubtitleLangs = nil
	}
	if len(selected) != 0 {
		var err error
		rows, err = s.store.Search(ctx, filtered)
		if err != nil {
			return fmt.Errorf("search stream facets: %w", err)
		}
	}

	counts := streamFacetCounts(rows, libraries, opts, query.Tokens, hdr)
	if hdr {
		facets.HDR = counts
	} else {
		facets.SubtitleLangs = counts
	}

	return nil
}

func streamFacetCounts(
	rows []SearchMatch,
	libraries []access.Library,
	opts SearchOptions,
	tokens []string,
	hdr bool,
) []SearchFacetCount {
	byID := make(map[string]access.Library, len(libraries))
	for _, lib := range libraries {
		byID[lib.ID] = lib
	}
	allow := libraryAllow(libraries, opts.LibrarySlugs, opts.LibraryType)
	groups := map[string][]SearchMatch{}
	for _, row := range visibleMatches(rows, byID) {
		values := row.SubtitleLangs
		if hdr {
			values = row.HDR
		}
		for _, value := range values {
			groups[value] = append(groups[value], row)
		}
	}

	counts := make([]SearchFacetCount, 0, len(groups))
	kind := resultKind(opts.Kind, opts.ShowKey)
	for value, group := range groups {
		count := len(hitsFor(group, kind, opts.ShowKey, allow, byID, tokens))
		if count == 0 {
			continue
		}
		counts = append(counts, SearchFacetCount{Value: value, Count: count})
	}
	sort.Slice(counts, func(left, right int) bool {
		return counts[left].Value < counts[right].Value
	})

	return counts
}
