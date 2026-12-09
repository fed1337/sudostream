package auth

import (
	"context"
	"errors"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestNormalizePlaybackPreferences(t *testing.T) {
	t.Parallel()

	allure.Test(t, "accepts more than three languages in priority order", func(a *allure.Context) {
		t := a.T()
		got := NormalizePlaybackPreferences(PlaybackPreferences{
			AudioLanguages:      []string{" EN ", "ru", "jpn", "de", "fr"},
			AutoSkipIntro:       true,
			AutoNextEpisode:     true,
			AutoEnableSubtitles: true,
			SubtitleLanguages:   []string{" DE ", "en", "ru"},
		})
		if len(got.AudioLanguages) != 5 || got.AudioLanguages[0] != "en" || got.AudioLanguages[4] != "fr" {
			t.Fatalf("got audio %+v", got.AudioLanguages)
		}
		if len(got.SubtitleLanguages) != 3 || got.SubtitleLanguages[0] != "de" {
			t.Fatalf("got subtitle %+v", got.SubtitleLanguages)
		}
		if !got.AutoSkipIntro || !got.AutoNextEpisode || !got.AutoEnableSubtitles {
			t.Fatalf("bools not preserved: %+v", got)
		}
	})

	allure.Test(t, "deduplicates while preserving first occurrence", func(a *allure.Context) {
		t := a.T()
		got := NormalizePlaybackPreferences(PlaybackPreferences{
			AudioLanguages:    []string{"en", "ru", "EN", "de"},
			SubtitleLanguages: []string{"ru", "RU", "en"},
		})
		if len(got.AudioLanguages) != 3 || got.AudioLanguages[1] != "ru" {
			t.Fatalf("got audio %+v", got.AudioLanguages)
		}
		if len(got.SubtitleLanguages) != 2 || got.SubtitleLanguages[0] != "ru" {
			t.Fatalf("got subtitle %+v", got.SubtitleLanguages)
		}
	})

	allure.Test(t, "empty list normalizes to empty slice", func(a *allure.Context) {
		t := a.T()
		got := NormalizePlaybackPreferences(PlaybackPreferences{
			AudioLanguages:    []string{"  ", ""},
			SubtitleLanguages: []string{"", " "},
		})
		if len(got.AudioLanguages) != 0 {
			t.Fatalf("got audio %+v", got.AudioLanguages)
		}
		if len(got.SubtitleLanguages) != 0 {
			t.Fatalf("got subtitle %+v", got.SubtitleLanguages)
		}
	})
}

func TestPlaybackPreferences_StoreUnavailable(t *testing.T) {
	t.Parallel()

	allure.Test(t, "update fails when auth store is unset", func(a *allure.Context) {
		t := a.T()
		service := &Service{}
		_, err := service.UpdatePlaybackPreferences(context.Background(), "user-id", PlaybackPreferences{
			AudioLanguages: []string{"en"},
		})
		if !errors.Is(err, errPlaybackStoreUnavailable) {
			t.Fatalf("expected errPlaybackStoreUnavailable, got %v", err)
		}
	})

	allure.Test(t, "playback languages empty when store is unset", func(a *allure.Context) {
		t := a.T()
		service := &Service{}
		langs, err := service.PlaybackAudioLanguages(context.Background(), "user-id")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(langs) != 0 {
			t.Fatalf("expected empty langs, got %v", langs)
		}
	})

	allure.Test(t, "get prefs returns defaults when store is unset", func(a *allure.Context) {
		t := a.T()
		service := &Service{}
		prefs, err := service.GetPlaybackPreferences(context.Background(), "user-id")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if prefs.AutoSkipIntro || prefs.AutoNextEpisode || len(prefs.AudioLanguages) != 0 {
			t.Fatalf("expected empty audio/auto defaults, got %+v", prefs)
		}
		if prefs.AutoEnableSubtitles || len(prefs.SubtitleLanguages) != 0 {
			t.Fatalf("expected subtitle defaults off/empty, got %+v", prefs)
		}
	})
}
