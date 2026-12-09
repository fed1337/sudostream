package auth_test

import (
	"context"
	"sudoStream/internal/auth"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestService_PlaybackPreferences(t *testing.T) {
	allure.Test(t, "playback prefs round-trip via auth service", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()
		service, _ := newAuthIntegration(ctx, t)
		admin := seedAdminUser(ctx, t, service)

		empty, err := service.PlaybackAudioLanguages(ctx, admin.ID)
		if err != nil {
			t.Fatalf("get empty: %v", err)
		}
		if len(empty) != 0 {
			t.Fatalf("expected no langs, got %v", empty)
		}

		saved, err := service.UpdatePlaybackPreferences(ctx, admin.ID, auth.PlaybackPreferences{
			AudioLanguages:    []string{" EN ", "ru"},
			AutoSkipIntro:     true,
			AutoNextEpisode:   true,
			SubtitleMode:      auth.SubtitleModePrefer,
			SubtitleLanguages: []string{" DE ", "en"},
		})
		if err != nil {
			t.Fatalf("update: %v", err)
		}
		if len(saved.AudioLanguages) != 2 || saved.AudioLanguages[0] != "en" {
			t.Fatalf("saved: %+v", saved.AudioLanguages)
		}
		if !saved.AutoSkipIntro || !saved.AutoNextEpisode {
			t.Fatalf("saved toggles: %+v", saved)
		}
		if saved.SubtitleMode != auth.SubtitleModePrefer ||
			len(saved.SubtitleLanguages) != 2 ||
			saved.SubtitleLanguages[0] != "de" {
			t.Fatalf("saved subtitle prefs: %+v", saved)
		}

		langs, err := service.PlaybackAudioLanguages(ctx, admin.ID)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		if len(langs) != 2 || langs[1] != "ru" {
			t.Fatalf("reload: %v", langs)
		}

		prefs, err := service.GetPlaybackPreferences(ctx, admin.ID)
		if err != nil {
			t.Fatalf("get prefs: %v", err)
		}
		if !prefs.AutoSkipIntro || !prefs.AutoNextEpisode {
			t.Fatalf("reloaded toggles: %+v", prefs)
		}
		if prefs.SubtitleMode != auth.SubtitleModePrefer || len(prefs.SubtitleLanguages) != 2 {
			t.Fatalf("reloaded subtitle prefs: %+v", prefs)
		}

		savedMany, err := service.UpdatePlaybackPreferences(ctx, admin.ID, auth.PlaybackPreferences{
			AudioLanguages:    []string{"en", "ru", "de", "fr"},
			SubtitleMode:      prefs.SubtitleMode,
			SubtitleLanguages: prefs.SubtitleLanguages,
			AutoSkipIntro:     prefs.AutoSkipIntro,
			AutoNextEpisode:   prefs.AutoNextEpisode,
		})
		if err != nil {
			t.Fatalf("save many langs: %v", err)
		}
		if len(savedMany.AudioLanguages) != 4 {
			t.Fatalf("expected 4 langs, got %+v", savedMany.AudioLanguages)
		}

		_, err = service.PlaybackAudioLanguages(ctx, "00000000-0000-0000-0000-000000000099")
		if err == nil {
			t.Fatal("expected error for missing user")
		}
	})
}
