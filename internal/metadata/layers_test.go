package metadata

import (
	"context"
	"sudoStream/internal/access"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestFilenameLayer_MultiEpisode(t *testing.T) {
	t.Parallel()

	allure.Test(t, "filename layer stores a multi-episode span with no tags", func(a *allure.Context) {
		t := a.T()
		canon := FilenameCanonical(access.LibraryTypeSeries, "Show/Show.S02E05E06.mkv")
		if canon.Show == nil || *canon.Show == "" {
			t.Fatalf("show=%v", canon.Show)
		}
		if canon.Season == nil || *canon.Season != 2 || canon.Episode == nil || *canon.Episode != 5 {
			t.Fatalf("season/episode=%v/%v", canon.Season, canon.Episode)
		}
		if canon.EpisodeEnd == nil || *canon.EpisodeEnd != 6 {
			t.Fatalf("episode_end=%v", canon.EpisodeEnd)
		}
	})
}

func TestResolveFields_UserLockAndContainerFallback(t *testing.T) {
	t.Parallel()

	allure.Test(t, "user title stays locked while a provider can set synopsis", func(a *allure.Context) {
		t := a.T()
		containerTitle := "From File"
		userTitle := "Edited"
		synopsis := "Provider plot"
		resolved := ResolveFields(
			access.LibraryTypeFilm,
			"films/From.File.1999.mkv",
			VideoFields{Title: &containerTitle},
			VideoFields{Title: &userTitle},
			VideoFields{Description: &synopsis},
			"provider:tmdb",
		)
		if resolved.Video.Title == nil || *resolved.Video.Title != userTitle {
			t.Fatalf("title=%v", resolved.Video.Title)
		}
		if resolved.Video.Description == nil || *resolved.Video.Description != synopsis {
			t.Fatalf("description=%v", resolved.Video.Description)
		}
		if resolved.Sources["title"] != SourceUser || resolved.Sources["description"] != "provider:tmdb" {
			t.Fatalf("sources=%v", resolved.Sources)
		}

		reverted := ResolveFields(
			access.LibraryTypeFilm,
			"films/From.File.1999.mkv",
			VideoFields{Title: &containerTitle},
			VideoFields{},
			VideoFields{Description: &synopsis},
			"provider:tmdb",
		)
		if reverted.Video.Title == nil || *reverted.Video.Title != containerTitle {
			t.Fatalf("reverted title=%v", reverted.Video.Title)
		}
	})
}

func TestAdaptTags_CommentAndSlash(t *testing.T) {
	t.Parallel()

	allure.Test(t, "comment is not a plot and a bare slash stays inside a name", func(a *allure.Context) {
		t := a.T()
		canon := AdaptTags(SchemeMatroska, map[string]string{
			"COMMENT":     "release group",
			"DESCRIPTION": "the plot",
			"ACTOR":       "Face/Off",
			"GENRE":       "Action / Crime",
			"TITLE-eng":   "English Title",
		})
		if canon.Comment == nil || *canon.Comment != "release group" {
			t.Fatalf("comment=%v", canon.Comment)
		}
		if canon.Description == nil || *canon.Description != "the plot" {
			t.Fatalf("description=%v", canon.Description)
		}
		if len(canon.Cast) != 1 || canon.Cast[0].Name != "Face/Off" {
			t.Fatalf("cast=%v", canon.Cast)
		}
		if len(canon.Genres) != 2 {
			t.Fatalf("genres=%v", canon.Genres)
		}
		if canon.Title == nil || *canon.Title != "English Title" {
			t.Fatalf("title=%v", canon.Title)
		}
		video := VideoFromCanonical(canon)
		if video.Description == nil || *video.Description != "the plot" {
			t.Fatalf("projected description=%v", video.Description)
		}
	})
}

func TestRemapContainer_KeepsTechnicalFields(t *testing.T) {
	t.Parallel()

	allure.Test(t, "remap rebuilds tags and keeps the previous probe duration", func(a *allure.Context) {
		t := a.T()
		duration := 12.5
		fields := RemapContainer(SchemeGeneric, map[string]string{
			"comment":     "junk",
			"description": "plot",
		}, VideoFields{DurationSeconds: &duration})
		if fields.Description == nil || *fields.Description != "plot" {
			t.Fatalf("description=%v", fields.Description)
		}
		if fields.DurationSeconds == nil || *fields.DurationSeconds != duration {
			t.Fatalf("duration=%v", fields.DurationSeconds)
		}
		if fields.ProbeScheme != SchemeGeneric || fields.ProbeRaw["comment"] != "junk" {
			t.Fatalf("capture=%s %#v", fields.ProbeScheme, fields.ProbeRaw)
		}
	})
}

func TestService_ProviderLeavesUserTitle(t *testing.T) {
	t.Parallel()

	allure.Test(t, "provider refresh updates synopsis and leaves the user title", func(a *allure.Context) {
		t := a.T()
		service, relPath := newSeriesServiceWithMedia(t)
		container := "Container"
		err := service.store.UpsertOriginal(
			context.Background(),
			testLibraryID,
			relPath,
			VideoFields{Title: &container, Description: newString("file plot")},
			time.Unix(0, 0).UTC(),
			1,
			time.Unix(0, 0).UTC(),
		)
		if err != nil {
			t.Fatalf("upsert: %v", err)
		}

		_, err = service.Patch(context.Background(), relPath, PatchRequest{
			Target: PatchTargetOverride,
			Fields: map[string]*jsonValue{fieldTitle: {raw: "Edited"}},
		}, "user-1")
		if err != nil {
			t.Fatalf("user patch: %v", err)
		}

		got, err := service.ApplyProviderFields(
			context.Background(),
			relPath,
			PatchTargetOverride,
			ProviderFields{Description: newString("provider plot")},
			"tmdb",
		)
		if err != nil {
			t.Fatalf("provider: %v", err)
		}
		if got.Effective.Title == nil || *got.Effective.Title != "Edited" {
			t.Fatalf("title=%v", got.Effective.Title)
		}
		if got.Effective.Description == nil || *got.Effective.Description != "provider plot" {
			t.Fatalf("description=%v", got.Effective.Description)
		}

		cleared, err := service.Patch(context.Background(), relPath, PatchRequest{
			Target: PatchTargetOverride,
			Fields: map[string]*jsonValue{fieldTitle: nil},
		}, "user-1")
		if err != nil {
			t.Fatalf("clear: %v", err)
		}
		if cleared.Effective.Title == nil || *cleared.Effective.Title != container {
			t.Fatalf("reverted title=%v", cleared.Effective.Title)
		}
	})
}

func TestService_RemapLibrary(t *testing.T) {
	t.Parallel()

	allure.Test(t, "remap rebuilds a stored title and skips files with no tags", func(a *allure.Context) {
		t := a.T()
		oldTitle := "Old"
		tagged := testLibraryID + "|films/Tagged.mkv"
		empty := testLibraryID + "|films/Empty.mkv"
		repo := &memoryRepository{rows: map[string]Row{
			tagged: {
				LibraryID: testLibraryID,
				RelPath:   "films/Tagged.mkv",
				Original:  VideoFields{Title: &oldTitle},
				Scheme:    SchemeMatroska,
				ContainerRaw: map[string]string{
					"TITLE": "From Tags",
				},
			},
			empty: {
				LibraryID: testLibraryID,
				RelPath:   "films/Empty.mkv",
				Original:  VideoFields{Title: &oldTitle},
			},
		}}
		service := &Service{store: repo}

		remapped, err := service.RemapLibrary(context.Background(), access.Library{ID: testLibraryID})
		if err != nil {
			t.Fatalf("remap: %v", err)
		}
		if remapped != 1 {
			t.Fatalf("remapped=%d", remapped)
		}
		if repo.rows[tagged].Original.Title == nil || *repo.rows[tagged].Original.Title != "From Tags" {
			t.Fatalf("title=%v", repo.rows[tagged].Original.Title)
		}
		if repo.rows[empty].Original.Title == nil || *repo.rows[empty].Original.Title != oldTitle {
			t.Fatalf("empty title=%v", repo.rows[empty].Original.Title)
		}

		repo.updateErr = context.Canceled
		remapped, err = service.RemapLibrary(context.Background(), access.Library{ID: testLibraryID})
		if err != nil {
			t.Fatalf("remap with write error: %v", err)
		}
		if remapped != 0 {
			t.Fatalf("remapped with write error=%d", remapped)
		}
	})
}

func TestRegistry_SearchWeightKnownAndMissing(t *testing.T) {
	t.Parallel()

	allure.Test(t, "registry search weight — title is A and comment is absent", func(a *allure.Context) {
		t := a.T()
		weights := map[string]string{}
		for _, field := range Registry() {
			weights[field.Key] = field.Weight
		}
		if weights["title"] != "A" {
			t.Fatalf("title weight=%q", weights["title"])
		}
		if weights["comment"] != "" || weights["missing"] != "" {
			t.Fatal("comment and unknown keys have no search weight")
		}
	})
}

func newString(value string) *string {
	return &value
}
