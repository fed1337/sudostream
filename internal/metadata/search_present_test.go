package metadata

import (
	"sudoStream/internal/access"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestPresentSearch_GroupsAndRanks(t *testing.T) {
	t.Parallel()

	allure.Test(t, "search groups a show and ranks titles above substring hits", func(a *allure.Context) {
		t := a.T()
		libraries := []access.Library{
			{ID: "series", Slug: "shows", Type: access.LibraryTypeSeries},
			{ID: "films", Slug: "films", Type: access.LibraryTypeFilm},
			{ID: "home", Slug: "home", Type: access.LibraryTypeOther},
		}
		year1994 := 1994
		year2011 := 2011
		matches := []SearchMatch{
			seriesMatch("friends/s01e01.mkv", "Friends", "friends", 3.1, 0, &year1994),
			seriesMatch("friends/s01e02.mkv", "Friends", "friends", 3.0, 0, &year1994),
			{
				LibraryID: "series", RelPath: "friends/s02e01.mkv", DisplayName: "The One with All the Friends",
				ShowTitle: "Friends", ShowKey: "friends", SearchKind: SearchKindSeriesEpisode,
				Score: 3.2, EpisodeScore: 0.35, EpisodeTitle: "The One with All the Friends", Year: &year1994,
			},
			{
				LibraryID: "films", RelPath: "Friends with Benefits.mkv", DisplayName: "Friends with Benefits",
				ShowTitle: "Friends with Benefits", SearchKind: SearchKindFilm, Score: 2.2, Year: &year2011,
			},
			{
				LibraryID: "home", RelPath: "my_friends_wedding.mkv", DisplayName: "my_friends_wedding",
				SearchKind: SearchKindVideo, Score: 1.2,
			},
			{
				LibraryID: "series", RelPath: "other/s01e01.mkv", DisplayName: "Other Show",
				ShowTitle: "Other Show", ShowKey: "other", SearchKind: SearchKindSeriesEpisode,
				Score: 0.2, EpisodeScore: 0.12, EpisodeTitle: "Pilot", Snippet: "they mention friends",
			},
			{
				LibraryID: "home", RelPath: "girlfriends.mkv", DisplayName: "girlfriends",
				SearchKind: SearchKindVideo, Score: 0.01,
			},
			{
				LibraryID: "series", RelPath: ".hidden/friends.mkv", DisplayName: "Hidden",
				ShowTitle: "Hidden", ShowKey: "hidden", SearchKind: SearchKindSeriesEpisode, Score: 9,
			},
		}

		page := PresentSearch(matches, libraries, SearchOptions{Limit: 20}, []string{"friends"})
		if page.Total != 7 {
			t.Fatalf("total=%d %#v", page.Total, hitLabels(page.Hits))
		}
		if page.Hits[0].Kind != SearchHitSeries || page.Hits[0].Title != "Friends" || page.Hits[0].MatchCount != 3 {
			t.Fatalf("series hit=%+v", page.Hits[0])
		}
		if page.Hits[1].Kind != SearchHitFilm || page.Hits[1].Title != "Friends with Benefits" {
			t.Fatalf("film hit=%+v", page.Hits[1])
		}
		if page.Hits[len(page.Hits)-1].Title != "girlfriends" {
			t.Fatalf("last=%+v", page.Hits[len(page.Hits)-1])
		}
		if !hasHit(page.Hits, SearchHitEpisode, SearchFieldEpisodeTitle) {
			t.Fatal("missing episode-title row")
		}
		if page.Hits[2].Path != "my_friends_wedding.mkv" && page.Hits[3].Path != "my_friends_wedding.mkv" {
			t.Fatalf("filename rank=%v", hitLabels(page.Hits))
		}

		flat := PresentSearch(matches, libraries, SearchOptions{
			Kind: SearchHitEpisode, Limit: 20,
		}, []string{"friends"})
		if flat.Total != 4 {
			t.Fatalf("flat episodes=%d", flat.Total)
		}

		drilled := PresentSearch(matches, libraries, SearchOptions{
			ShowKey: "friends", Limit: 20,
		}, []string{"friends"})
		if drilled.Total != 3 {
			t.Fatalf("drill-in=%d", drilled.Total)
		}
		for _, hit := range drilled.Hits {
			if hit.Kind != SearchHitEpisode || hit.ShowKey != "friends" {
				t.Fatalf("drill hit=%+v", hit)
			}
		}

		films := PresentSearch(matches, libraries, SearchOptions{
			LibrarySlugs: []string{"films"}, Limit: 20,
		}, []string{"friends"})
		if films.Total != 1 || films.Hits[0].LibrarySlug != "films" {
			t.Fatalf("library filter=%+v", films.Hits)
		}
	})
}

func TestPresentSearch_SortsByYear(t *testing.T) {
	t.Parallel()

	allure.Test(t, "search year sort lists newer films first", func(a *allure.Context) {
		t := a.T()
		older := 1994
		newer := 2011
		libraries := []access.Library{{ID: "films", Slug: "films", Type: access.LibraryTypeFilm}}
		matches := []SearchMatch{
			{LibraryID: "films", RelPath: "old.mkv", DisplayName: "Older", SearchKind: SearchKindFilm, Year: &older, IndexedAt: time.Unix(10, 0)},
			{LibraryID: "films", RelPath: "new.mkv", DisplayName: "Newer", SearchKind: SearchKindFilm, Year: &newer, IndexedAt: time.Unix(20, 0)},
		}
		page := PresentSearch(matches, libraries, SearchOptions{Sort: SearchSortYear, Limit: 10}, []string{"f"})
		if len(page.Hits) != 2 || page.Hits[0].Path != "new.mkv" {
			t.Fatalf("hits=%+v", page.Hits)
		}
		added := PresentSearch(matches, libraries, SearchOptions{Sort: SearchSortAdded, Limit: 10}, []string{"f"})
		if added.Hits[0].Path != "new.mkv" {
			t.Fatalf("added=%+v", added.Hits)
		}
		titled := PresentSearch(matches, libraries, SearchOptions{Sort: SearchSortTitle, Limit: 10}, []string{"f"})
		if titled.Hits[0].Title != "Newer" {
			t.Fatalf("title=%+v", titled.Hits)
		}

		short := 10.0
		long := 90.0
		matches[0].DurationSeconds = &short
		matches[1].DurationSeconds = &long
		byDuration := PresentSearch(matches, libraries, SearchOptions{Sort: SearchSortDuration, Limit: 10}, []string{"f"})
		if byDuration.Hits[0].Path != "new.mkv" {
			t.Fatalf("duration=%+v", byDuration.Hits)
		}

		matches[0].Score = 1
		matches[1].Score = 1
		matches[0].SearchKind = SearchKindVideo
		matches[1].SearchKind = SearchKindFilm
		tied := PresentSearch(matches, libraries, SearchOptions{Limit: 10}, []string{"f"})
		if tied.Hits[0].Kind != SearchHitFilm {
			t.Fatalf("tie=%+v", tied.Hits)
		}
	})
}

func seriesMatch(path, show, showKey string, score, episodeScore float64, year *int) SearchMatch {
	return SearchMatch{
		LibraryID:    "series",
		RelPath:      path,
		DisplayName:  show,
		ShowTitle:    show,
		ShowKey:      showKey,
		SearchKind:   SearchKindSeriesEpisode,
		Score:        score,
		EpisodeScore: episodeScore,
		Year:         year,
	}
}

func hasHit(hits []SearchHit, kind, field string) bool {
	for _, hit := range hits {
		if hit.Kind == kind && hit.MatchField == field {
			return true
		}
	}

	return false
}

func hitLabels(hits []SearchHit) []string {
	labels := make([]string, len(hits))
	for index, hit := range hits {
		labels[index] = hit.Kind + ":" + hit.Title
	}

	return labels
}
