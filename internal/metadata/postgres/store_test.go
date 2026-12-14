package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sudoStream/internal/access"
	"sudoStream/internal/db"
	"sudoStream/internal/metadata"
	"sudoStream/internal/watch"
	"testing"
	"time"

	accesspostgres "sudoStream/internal/access/postgres"
	watchpostgres "sudoStream/internal/watch/postgres"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

const (
	testStorePilotTitle    = "Pilot"
	testStoreOverrideTitle = "Override"
	testStoreLibrarySlug   = "series"
	testStoreUserID        = "00000000-0000-0000-0000-000000000001"
	testStoreContinuePath  = "films/mid.mp4"
)

//nolint:paralleltest,gocognit,cyclop,funlen // integration tests share SUDOSTREAM_DATABASE_URL fixture
func TestStore_MetadataCRUD(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"postgres metadata store upserts probes and deletes paths",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			database := setupMetadataTestDatabase(ctx, t)
			accessStore := accesspostgres.NewStore(database.GORM)
			store := NewStore(database.GORM)

			library, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug:    testStoreLibrarySlug,
				RelPath: testStoreLibrarySlug,
				Name:    "Series",
				Type:    access.LibraryTypeSeries,
			})
			if err != nil {
				t.Fatalf("upsert library: %v", err)
			}

			relPath := "series/Demo/S01E01.mkv"
			title := testStorePilotTitle
			ed2kHash := "d41d8cd98f00b204e9800998ecf8427e"
			mtime := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
			size := int64(1024)
			probedAt := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)

			err = store.UpsertOriginal(
				ctx,
				library.ID,
				relPath,
				metadata.VideoFields{Title: &title, Ed2kHash: &ed2kHash, HashFileSize: &size},
				mtime,
				size,
				probedAt,
			)
			if err != nil {
				t.Fatalf("upsert original: %v", err)
			}

			row, err := store.Get(ctx, library.ID, relPath)
			if err != nil {
				t.Fatalf("get metadata: %v", err)
			}
			if row.Original.Title == nil || *row.Original.Title != testStorePilotTitle {
				t.Fatalf("unexpected original title: %#v", row.Original.Title)
			}
			if row.ProbedAt == nil || !row.ProbedAt.Equal(probedAt) {
				t.Fatalf("unexpected probed_at: %#v", row.ProbedAt)
			}

			needsProbe, err := store.NeedsProbe(ctx, library.ID, relPath, mtime, size)
			if err != nil {
				t.Fatalf("needs probe unchanged: %v", err)
			}
			if needsProbe {
				t.Fatal("expected cached stat to skip probe")
			}

			needsProbe, err = store.NeedsProbe(ctx, library.ID, relPath, mtime.Add(time.Hour), size)
			if err != nil {
				t.Fatalf("needs probe changed mtime: %v", err)
			}
			if !needsProbe {
				t.Fatal("expected mtime change to require probe")
			}

			overrideTitle := testStoreOverrideTitle
			updatedAt := time.Now().UTC()
			err = store.UpdateOverride(
				ctx,
				library.ID,
				relPath,
				metadata.StoredOverride{VideoFields: metadata.VideoFields{Title: &overrideTitle}},
				updatedAt,
				testStoreUserID,
			)
			if err != nil {
				t.Fatalf("update override: %v", err)
			}

			row, err = store.Get(ctx, library.ID, relPath)
			if err != nil {
				t.Fatalf("get after override: %v", err)
			}
			if row.Override.Title == nil || *row.Override.Title != testStoreOverrideTitle {
				t.Fatalf("unexpected override title: %#v", row.Override.Title)
			}
			if row.OverriddenBy == nil || *row.OverriddenBy != testStoreUserID {
				t.Fatalf("unexpected overridden_by: %#v", row.OverriddenBy)
			}

			paths, err := store.ListIndexedPaths(ctx, library.ID)
			if err != nil {
				t.Fatalf("list indexed paths: %v", err)
			}
			if len(paths) != 1 || paths[0] != relPath {
				t.Fatalf("unexpected indexed paths: %#v", paths)
			}

			active, err := store.ListActiveIndexedPaths(ctx, library.ID)
			if err != nil {
				t.Fatalf("list active indexed paths: %v", err)
			}
			if len(active) != 1 || active[0] != relPath {
				t.Fatalf("unexpected active indexed paths: %#v", active)
			}

			err = store.DeletePath(ctx, library.ID, relPath)
			if err != nil {
				t.Fatalf("delete path: %v", err)
			}

			_, err = store.Get(ctx, library.ID, relPath)
			if !errors.Is(err, metadata.ErrNotFound) {
				t.Fatalf("expected not found after delete, got %v", err)
			}

			needsProbe, err = store.NeedsProbe(ctx, library.ID, relPath, mtime, size)
			if err != nil {
				t.Fatalf("needs probe missing row: %v", err)
			}
			if !needsProbe {
				t.Fatal("expected missing row to require probe")
			}
		},
	)
}

func TestStore_LayersKeepUserTitle(t *testing.T) { //nolint:paralleltest
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "postgres layers keep a user title when a provider writes a plot", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		database := setupMetadataTestDatabase(ctx, t)
		accessStore := accesspostgres.NewStore(database.GORM)
		store := NewStore(database.GORM)

		library, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug:    "layers",
			RelPath: "layers",
			Name:    "Layers",
			Type:    access.LibraryTypeSeries,
		})
		if err != nil {
			t.Fatalf("upsert library: %v", err)
		}

		fileTitle := "File Title"
		relPath := "layers/Show.S02E05E06.mkv"
		now := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
		err = store.UpsertOriginal(ctx, library.ID, relPath, metadata.VideoFields{
			Title:       &fileTitle,
			ProbeScheme: metadata.SchemeMatroska,
			ProbeRaw:    map[string]string{"TITLE": fileTitle},
		}, now, 8, now)
		if err != nil {
			t.Fatalf("upsert: %v", err)
		}

		row, err := store.Get(ctx, library.ID, relPath)
		if err != nil {
			t.Fatalf("get: %v", err)
		}
		if row.Scheme != metadata.SchemeMatroska || row.ContainerRaw["TITLE"] != fileTitle {
			t.Fatalf("container capture scheme=%s raw=%#v", row.Scheme, row.ContainerRaw)
		}

		userTitle := "User Title"
		err = store.UpdateOverride(
			ctx,
			library.ID,
			relPath,
			metadata.StoredOverride{VideoFields: metadata.VideoFields{Title: &userTitle}},
			now,
			"user:1",
		)
		if err != nil {
			t.Fatalf("user override: %v", err)
		}

		plot := "Provider plot"
		err = store.UpdateOverride(
			ctx,
			library.ID,
			relPath,
			metadata.StoredOverride{VideoFields: metadata.VideoFields{Description: &plot}},
			now,
			"provider:tmdb",
		)
		if err != nil {
			t.Fatalf("provider override: %v", err)
		}

		row, err = store.Get(ctx, library.ID, relPath)
		if err != nil {
			t.Fatalf("get layers: %v", err)
		}
		if row.Override.Title == nil || *row.Override.Title != userTitle {
			t.Fatalf("user title=%v", row.Override.Title)
		}
		if row.Provider.Description == nil || *row.Provider.Description != plot {
			t.Fatalf("provider description=%v", row.Provider.Description)
		}
		if row.ProviderKey != "provider:tmdb" {
			t.Fatalf("provider key=%s", row.ProviderKey)
		}
		if row.OverriddenBy == nil || *row.OverriddenBy != "user:1" {
			t.Fatalf("overridden_by=%v", row.OverriddenBy)
		}

		missing := "layers/missing.mkv"
		err = store.UpdateOverride(
			ctx,
			library.ID,
			missing,
			metadata.StoredOverride{VideoFields: metadata.VideoFields{Description: &plot}},
			now,
			"provider:tmdb",
		)
		if err != nil {
			t.Fatalf("provider on new path: %v", err)
		}
		row, err = store.Get(ctx, library.ID, missing)
		if err != nil {
			t.Fatalf("get missing: %v", err)
		}
		if row.Provider.Description == nil || *row.Provider.Description != plot {
			t.Fatalf("new provider description=%v", row.Provider.Description)
		}
		if row.OverriddenBy == nil || *row.OverriddenBy != "provider:tmdb" {
			t.Fatalf("new overridden_by=%v", row.OverriddenBy)
		}
	})
}

func TestStore_ListUnwatchedHidesCompletedAndContinue( //nolint:cyclop,paralleltest
	t *testing.T,
) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"unwatched shelf hides completed and in-progress titles",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			database := setupMetadataTestDatabase(ctx, t)
			accessStore := accesspostgres.NewStore(database.GORM)
			store := NewStore(database.GORM)
			watchStore := watchpostgres.NewStore(database.GORM)

			library, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug:    "films",
				RelPath: "films",
				Name:    "Films",
				Type:    access.LibraryTypeFilm,
			})
			if err != nil {
				t.Fatalf("upsert library: %v", err)
			}

			probe := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
			for _, relPath := range []string{
				"films/plain.mp4",
				"films/done.mp4",
				testStoreContinuePath,
			} {
				title := relPath
				err = store.UpsertOriginal(
					ctx,
					library.ID,
					relPath,
					metadata.VideoFields{Title: &title},
					probe,
					1024,
					probe,
				)
				if err != nil {
					t.Fatalf("upsert %s: %v", relPath, err)
				}
			}

			err = watchStore.Upsert(ctx, testStoreUserID, library.ID, "films/done.mp4", watch.State{
				Watched: true,
			})
			if err != nil {
				t.Fatalf("mark watched: %v", err)
			}
			position := 40.0
			duration := 100.0
			err = watchStore.Upsert(
				ctx,
				testStoreUserID,
				library.ID,
				testStoreContinuePath,
				watch.State{PositionSeconds: &position, DurationSeconds: &duration},
			)
			if err != nil {
				t.Fatalf("mark continue: %v", err)
			}

			rows, err := store.ListUnwatched(ctx, testStoreUserID, []string{library.ID}, 10, 0)
			if err != nil || len(rows) != 1 || rows[0].RelPath != "films/plain.mp4" {
				t.Fatalf("list unwatched: %#v err=%v", rows, err)
			}
			total, err := store.CountUnwatched(ctx, testStoreUserID, []string{library.ID})
			if err != nil || total != 1 {
				t.Fatalf("count unwatched: %d err=%v", total, err)
			}

			counts, err := store.CountByLibraries(ctx, []string{library.ID})
			if err != nil || counts[library.ID] != 3 {
				t.Fatalf("count by libraries: %#v err=%v", counts, err)
			}

			shelf, err := store.ListShelfItems(
				ctx,
				[]string{library.ID},
				[]string{testStoreContinuePath},
			)
			if err != nil || len(shelf) != 1 || shelf[0].Title != testStoreContinuePath {
				t.Fatalf("list shelf items: %#v err=%v", shelf, err)
			}
		},
	)
}

func TestStore_Search_SceneRelease( //nolint:cyclop,paralleltest // integration search + trash filter
	t *testing.T,
) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"search_document matches scene-release friends via ILIKE tokens",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			database := setupMetadataTestDatabase(ctx, t)
			accessStore := accesspostgres.NewStore(database.GORM)
			store := NewStore(database.GORM)

			library, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug:    testStoreLibrarySlug,
				RelPath: testStoreLibrarySlug,
				Name:    "Series",
				Type:    access.LibraryTypeSeries,
			})
			if err != nil {
				t.Fatalf("upsert library: %v", err)
			}

			relPath := "friends/[linuxisos.ru].friends.s01.e01.mkv"
			err = store.UpsertOriginal(
				ctx,
				library.ID,
				relPath,
				metadata.VideoFields{},
				time.Now().UTC(),
				4,
				time.Now().UTC(),
			)
			if err != nil {
				t.Fatalf("upsert: %v", err)
			}

			tokens := metadata.NormalizeSearchQuery("friends")
			rows, err := store.Search(ctx, metadata.SearchQuery{
				LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "friends",
			})
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			if len(rows) != 1 || rows[0].RelPath != relPath {
				t.Fatalf("rows=%+v", rows)
			}
			if rows[0].DisplayName == "" {
				t.Fatal("search rows must include catalog_display_name title for batch hydrate")
			}
			if rows[0].ShowKey == "" {
				t.Fatal("search rows must include catalog_show_key for series hydrate")
			}

			hidden := ".trash/item/friends.mkv"
			err = store.UpsertOriginal(
				ctx,
				library.ID,
				hidden,
				metadata.VideoFields{},
				time.Now().UTC(),
				4,
				time.Now().UTC(),
			)
			if err != nil {
				t.Fatalf("upsert trash: %v", err)
			}

			rows, err = store.Search(ctx, metadata.SearchQuery{
				LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "friends",
			})
			if err != nil {
				t.Fatalf("search after trash: %v", err)
			}
			if len(rows) != 1 || rows[0].RelPath != relPath {
				t.Fatalf("trash leaked: rows=%+v", rows)
			}

			err = store.MarkTrashed(ctx, library.ID, relPath, time.Now().UTC())
			if err != nil {
				t.Fatalf("mark trashed: %v", err)
			}

			rows, err = store.Search(ctx, metadata.SearchQuery{
				LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "friends",
			})
			if err != nil {
				t.Fatalf("search after mark trashed: %v", err)
			}
			if len(rows) != 0 {
				t.Fatalf("soft-deleted original leaked: rows=%+v", rows)
			}

			err = store.ClearTrashed(ctx, library.ID, relPath)
			if err != nil {
				t.Fatalf("clear trashed: %v", err)
			}
			rows, err = store.Search(ctx, metadata.SearchQuery{
				LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "friends",
			})
			if err != nil || len(rows) != 1 {
				t.Fatalf("after clear: rows=%+v err=%v", rows, err)
			}
		},
	)
}

func TestStore_MarkTrashedExcludesCatalog( //nolint:cyclop,paralleltest // integration soft-delete
	t *testing.T,
) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"mark trashed hides film from catalog page until cleared",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			database := setupMetadataTestDatabase(ctx, t)
			accessStore := accesspostgres.NewStore(database.GORM)
			store := NewStore(database.GORM)
			now := time.Now().UTC()

			films, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug: "films-trash-flag", RelPath: "films-trash-flag", Name: "Films",
				Type: access.LibraryTypeFilm,
			})
			if err != nil {
				t.Fatalf("upsert films: %v", err)
			}

			relPath := "films-trash-flag/Movie (2020).mkv"
			title := "Movie"
			year := 2020
			err = store.UpsertOriginal(
				ctx,
				films.ID,
				relPath,
				metadata.VideoFields{Title: &title, Year: &year},
				now,
				10,
				now,
			)
			if err != nil {
				t.Fatalf("upsert: %v", err)
			}

			rows, total, err := store.ListCatalogMoviesPage(ctx, films.ID, 20, 0)
			if err != nil || total != 1 || len(rows) != 1 {
				t.Fatalf("before trash: rows=%+v total=%d err=%v", rows, total, err)
			}

			err = store.MarkTrashed(ctx, films.ID, relPath, now)
			if err != nil {
				t.Fatalf("mark: %v", err)
			}
			rows, total, err = store.ListCatalogMoviesPage(ctx, films.ID, 20, 0)
			if err != nil || total != 0 || len(rows) != 0 {
				t.Fatalf("after mark: rows=%+v total=%d err=%v", rows, total, err)
			}

			active, err := store.ListActiveIndexedPaths(ctx, films.ID)
			if err != nil || len(active) != 0 {
				t.Fatalf("active paths after mark: %+v err=%v", active, err)
			}

			err = store.ClearTrashed(ctx, films.ID, relPath)
			if err != nil {
				t.Fatalf("clear: %v", err)
			}
			rows, total, err = store.ListCatalogMoviesPage(ctx, films.ID, 20, 0)
			if err != nil || total != 1 || len(rows) != 1 {
				t.Fatalf("after clear: rows=%+v total=%d err=%v", rows, total, err)
			}
		},
	)
}

func TestStore_CatalogDenormQueries( //nolint:cyclop,funlen,paralleltest // integration denorm list/agg
	t *testing.T,
) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"catalog denorm columns support film page and series season episode queries",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			database := setupMetadataTestDatabase(ctx, t)
			accessStore := accesspostgres.NewStore(database.GORM)
			store := NewStore(database.GORM)
			now := time.Now().UTC()

			films, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug: "films-denorm", RelPath: "films-denorm", Name: "Films",
				Type: access.LibraryTypeFilm,
			})
			if err != nil {
				t.Fatalf("upsert films: %v", err)
			}
			series, err := accessStore.UpsertLibrary(ctx, access.Library{
				Slug: "series-denorm", RelPath: "series-denorm", Name: "Series",
				Type: access.LibraryTypeSeries,
			})
			if err != nil {
				t.Fatalf("upsert series: %v", err)
			}

			err = store.UpsertOriginal(
				ctx, films.ID, "films-denorm/Blow.2001.mkv",
				metadata.VideoFields{}, now, 10, now,
			)
			if err != nil {
				t.Fatalf("upsert film: %v", err)
			}
			movies, total, err := store.ListCatalogMoviesPage(ctx, films.ID, 20, 0)
			if err != nil || total != 1 || len(movies) != 1 {
				t.Fatalf("movies=%+v total=%d err=%v", movies, total, err)
			}
			if movies[0].Title == "" {
				t.Fatal("expected denorm film title")
			}

			ep1 := "series-denorm/Melrose Place/Melrose Place 1х01.mkv"
			ep2 := "series-denorm/Melrose Place/Melrose Place 1х02.mkv"
			for _, rel := range []string{ep1, ep2} {
				err = store.UpsertOriginal(ctx, series.ID, rel, metadata.VideoFields{}, now, 10, now)
				if err != nil {
					t.Fatalf("upsert episode %s: %v", rel, err)
				}
			}

			shows, showTotal, err := store.ListCatalogShowsPage(ctx, series.ID, 20, 0)
			if err != nil || showTotal != 1 || len(shows) != 1 {
				t.Fatalf("shows=%+v total=%d err=%v", shows, showTotal, err)
			}
			showKey := shows[0].ShowKey
			if showKey == "" {
				t.Fatal("expected show key")
			}

			agg, ok, err := store.GetCatalogShowAgg(ctx, series.ID, showKey)
			if err != nil || !ok || len(agg.Seasons) != 1 {
				t.Fatalf("agg=%+v ok=%v err=%v", agg, ok, err)
			}

			exists, err := store.CatalogShowExists(ctx, series.ID, showKey)
			if err != nil || !exists {
				t.Fatalf("exists=%v err=%v", exists, err)
			}

			episodes, epTotal, err := store.ListCatalogSeasonEpisodes(
				ctx, series.ID, showKey, 1, 0, 0,
			)
			if err != nil || epTotal != 2 || len(episodes) != 2 {
				t.Fatalf("episodes=%+v total=%d err=%v", episodes, epTotal, err)
			}
		},
	)
}

func TestStore_Search_AccentFold(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "search folds accents in the document and the query", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		database := setupMetadataTestDatabase(ctx, t)
		accessStore := accesspostgres.NewStore(database.GORM)
		store := NewStore(database.GORM)

		library, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug:    "films-fold",
			RelPath: "films-fold",
			Name:    "Films",
			Type:    access.LibraryTypeFilm,
		})
		if err != nil {
			t.Fatalf("upsert library: %v", err)
		}

		relPath := "cafe.mkv"
		title := "Café de Flore"
		err = store.UpsertOriginal(
			ctx,
			library.ID,
			relPath,
			metadata.VideoFields{Title: &title},
			time.Now().UTC(),
			4,
			time.Now().UTC(),
		)
		if err != nil {
			t.Fatalf("upsert: %v", err)
		}

		tokens := metadata.NormalizeSearchQuery("café")
		rows, err := store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "cafe",
		})
		if err != nil {
			t.Fatalf("search folded query: %v", err)
		}
		if len(rows) != 1 || rows[0].DisplayName != title {
			t.Fatalf("fresh row: rows=%+v", rows)
		}

		err = store.db.WithContext(ctx).Exec(
			`UPDATE media_metadata
			 SET search_document = ?, search_fold_version = 0,
			     search_tsv = ''::tsvector, search_episode_tsv = ''::tsvector,
			     search_title = ?
			 WHERE library_id = ? AND rel_path = ?`,
			"café de flore",
			"café de flore",
			library.ID,
			relPath,
		).Error
		if err != nil {
			t.Fatalf("reset fold: %v", err)
		}

		rows, err = store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "cafe",
		})
		if err != nil {
			t.Fatalf("search stale document: %v", err)
		}
		if len(rows) != 0 {
			t.Fatalf("stale accented document matched cafe: rows=%+v", rows)
		}

		updated, err := store.BackfillCatalogDenorm(ctx)
		if err != nil {
			t.Fatalf("backfill: %v", err)
		}
		if updated != 1 {
			t.Fatalf("backfill rows: %d", updated)
		}

		rows, err = store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{library.ID}, Tokens: tokens, Text: "cafe",
		})
		if err != nil {
			t.Fatalf("search after backfill: %v", err)
		}
		if len(rows) != 1 || rows[0].DisplayName != title {
			t.Fatalf("after backfill: rows=%+v", rows)
		}

		var stored metadataModel
		err = store.db.WithContext(ctx).
			Where("library_id = ? AND rel_path = ?", library.ID, relPath).
			First(&stored).Error
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		if stored.SearchFoldVersion != metadata.SearchFoldVersion {
			t.Fatalf("fold version: %d", stored.SearchFoldVersion)
		}
		if stored.CatalogDisplayName != title {
			t.Fatalf("display name folded: %q", stored.CatalogDisplayName)
		}

		again, err := store.BackfillCatalogDenorm(ctx)
		if err != nil {
			t.Fatalf("second backfill: %v", err)
		}
		if again != 0 {
			t.Fatalf("second backfill rows: %d", again)
		}
	})
}

func TestStore_Search_RankGroups(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "search ranks a show above a film and a substring filename", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		database := setupMetadataTestDatabase(ctx, t)
		accessStore := accesspostgres.NewStore(database.GORM)
		store := NewStore(database.GORM)

		series, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug: "shows", RelPath: "shows", Name: "Shows", Type: access.LibraryTypeSeries,
		})
		if err != nil {
			t.Fatalf("series library: %v", err)
		}
		films, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug: "films", RelPath: "films", Name: "Films", Type: access.LibraryTypeFilm,
		})
		if err != nil {
			t.Fatalf("film library: %v", err)
		}
		home, err := accessStore.UpsertLibrary(ctx, access.Library{
			Slug: "home", RelPath: "home", Name: "Home", Type: access.LibraryTypeOther,
		})
		if err != nil {
			t.Fatalf("home library: %v", err)
		}

		show := "Friends"
		episodeTitle := "The One with All the Friends"
		filmTitle := "Friends with Benefits"
		now := time.Now().UTC()
		rows := []struct {
			library access.Library
			path    string
			fields  metadata.VideoFields
		}{
			{series, "shows/friends/s01e01.mkv", metadata.VideoFields{Show: &show}},
			{series, "shows/friends/s02e01.mkv", metadata.VideoFields{Show: &show, EpisodeTitle: &episodeTitle}},
			{films, "films/Friends with Benefits.mkv", metadata.VideoFields{Title: &filmTitle}},
			{home, "home/girlfriends.mkv", metadata.VideoFields{}},
		}
		for _, row := range rows {
			err = store.UpsertOriginal(ctx, row.library.ID, row.path, row.fields, now, 4, now)
			if err != nil {
				t.Fatalf("upsert %s: %v", row.path, err)
			}
		}

		tokens := metadata.NormalizeSearchQuery("friends")
		matches, err := store.Search(ctx, metadata.SearchQuery{
			LibraryIDs: []string{series.ID, films.ID, home.ID},
			Tokens:     tokens,
			Text:       "friends",
		})
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		page := metadata.PresentSearch(matches, []access.Library{series, films, home}, metadata.SearchOptions{
			Limit: 20,
		}, tokens)
		if page.Total < 3 {
			t.Fatalf("hits=%+v", page.Hits)
		}
		if page.Hits[0].Kind != metadata.SearchHitSeries || page.Hits[0].MatchCount != 2 {
			t.Fatalf("first=%+v", page.Hits[0])
		}
		if page.Hits[1].Kind != metadata.SearchHitFilm {
			t.Fatalf("second=%+v", page.Hits[1])
		}
		last := page.Hits[len(page.Hits)-1]
		if last.Path != "home/girlfriends.mkv" {
			t.Fatalf("last=%+v", last)
		}
	})
}

// setupMetadataTestDatabase provisions an isolated Postgres schema per test.
func setupMetadataTestDatabase(ctx context.Context, t *testing.T) *db.Database {
	t.Helper()

	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	schema := provisionMetadataSchema(ctx, t)

	opts := db.PoolOptionsFromEnv()
	opts.SearchPath = schema

	database, err := db.Open(ctx, os.Getenv("SUDOSTREAM_DATABASE_URL"), opts)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(database.Close)

	err = db.Migrate(database.SQLDB())
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}

	_, err = database.SQLDB().ExecContext(ctx, `
		INSERT INTO users (id, email, password_hash, role, enabled, must_change_password)
		VALUES ($1, 'metadata-store-test@example.com', 'hash', 'admin', TRUE, FALSE)
	`, testStoreUserID)
	if err != nil {
		t.Fatalf("seed metadata store test user: %v", err)
	}

	return database
}

func provisionMetadataSchema(ctx context.Context, t *testing.T) string {
	t.Helper()

	buf := make([]byte, 8)
	_, err := rand.Read(buf)
	if err != nil {
		t.Fatalf("generate schema suffix: %v", err)
	}
	schema := "metadata_it_" + hex.EncodeToString(buf)

	err = db.CreateSchema(ctx, os.Getenv("SUDOSTREAM_DATABASE_URL"), schema)
	if err != nil {
		t.Fatalf("create schema: %v", err)
	}

	//nolint:contextcheck // cleanup runs after the test context is cancelled
	t.Cleanup(func() {
		dropCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		dropErr := db.DropSchema(dropCtx, os.Getenv("SUDOSTREAM_DATABASE_URL"), schema)
		if dropErr != nil {
			t.Errorf("drop schema %s: %v", schema, dropErr)
		}
	})

	return schema
}
