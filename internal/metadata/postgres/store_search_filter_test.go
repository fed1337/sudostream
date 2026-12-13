package postgres

import (
	"context"
	"os"
	"sudoStream/internal/access"
	"sudoStream/internal/metadata"
	"testing"
	"time"

	accesspostgres "sudoStream/internal/access/postgres"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestStore_Search_GenreFilter(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "genre filter keeps the matching indexed video", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		database := setupMetadataTestDatabase(ctx, t)
		accessStore := accesspostgres.NewStore(database.GORM)
		store := NewStore(database.GORM)

		library, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug:    "filter-series",
			RelPath: "filter-series",
			Name:    "Filter series",
			Type:    access.LibraryTypeSeries,
		})
		if err != nil {
			t.Fatalf("upsert library: %v", err)
		}

		height := 1080
		duration := 90.0
		codec := "h264"
		studio := "Warner"
		country := "US"
		rating := "PG"
		comedy := "filter/friends.comedy.mkv"
		drama := "filter/friends.drama.mkv"
		err = store.UpsertOriginal(ctx, library.ID, comedy, metadata.VideoFields{
			Genres:          []string{"Comedy"},
			Height:          &height,
			DurationSeconds: &duration,
			VideoCodec:      &codec,
			AudioLanguages:  []string{"en"},
			Actors:          []string{"Matt LeBlanc"},
			Studio:          &studio,
			Country:         &country,
			ContentRating:   &rating,
		}, time.Now().UTC(), 4, time.Now().UTC())
		if err != nil {
			t.Fatalf("upsert comedy: %v", err)
		}
		err = store.UpsertOriginal(ctx, library.ID, drama, metadata.VideoFields{
			Genres: []string{"Drama"},
		}, time.Now().UTC(), 4, time.Now().UTC())
		if err != nil {
			t.Fatalf("upsert drama: %v", err)
		}

		tokens := metadata.NormalizeSearchQuery("friends")
		minSize := int64(1)
		maxSize := int64(10)
		rows, err := store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID},
			Tokens:     tokens,
			Text:       "friends",
			Filters: metadata.SearchFilters{
				Genres:      []string{metadata.FoldSearchText("Comedy")},
				Resolutions: []string{"1080p"},
				VideoCodecs: []string{metadata.FoldSearchText(codec)},
				AudioLangs:  []string{metadata.FoldSearchText("en")},
				Duration:    metadata.SearchDurationShort,
				Added:       metadata.SearchAddedYear,
				People:      []string{metadata.FoldSearchText("Matt LeBlanc")},
				PersonRole:  "cast",
				Studios:     []string{metadata.FoldSearchText(studio)},
				Countries:   []string{metadata.FoldSearchText(country)},
				Ratings:     []string{metadata.FoldSearchText(rating)},
				SizeMin:     &minSize,
				SizeMax:     &maxSize,
				Meta:        []string{"missing_year"},
				Watch:       metadata.SearchWatchUnwatched,
				UserID:      "00000000-0000-0000-0000-000000000001",
			},
		})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		if len(rows) != 1 || rows[0].RelPath != comedy {
			t.Fatalf("rows=%+v", rows)
		}

		titleTokens := metadata.NormalizeSearchQuery("filter")
		titled, err := store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID},
			Tokens:     titleTokens,
			Text:       "filter",
			Filters:    metadata.SearchFilters{TitleOnly: true, Genres: []string{"comedy"}},
		})
		if err != nil {
			t.Fatalf("title search: %v", err)
		}
		if len(titled) != 1 || titled[0].RelPath != comedy {
			t.Fatalf("titled=%+v", titled)
		}

		favorite, err := store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID},
			Tokens:     tokens,
			Text:       "friends",
			Filters: metadata.SearchFilters{
				Favorite: true,
				Watch:    metadata.SearchWatchWatched,
				UserID:   "00000000-0000-0000-0000-000000000001",
				Duration: metadata.SearchDurationFilm,
				Added:    metadata.SearchAddedWeek,
				People:   []string{metadata.FoldSearchText("Matt LeBlanc")},
				Meta:     []string{"edited", "nfo", "no_ids", "identity_conflict", "missing_title"},
			},
		})
		if err != nil {
			t.Fatalf("favorite search: %v", err)
		}
		if len(favorite) != 0 {
			t.Fatalf("favorite rows=%+v", favorite)
		}
	})
}
