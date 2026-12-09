package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var errPlaybackStoreUnavailable = errors.New("auth store unavailable")

// PlaybackPreferences holds per-user playback defaults (E-28 + E-45).
type PlaybackPreferences struct {
	AudioLanguages  []string `json:"audioLanguages"`
	AutoSkipIntro   bool     `json:"autoSkipIntro"`
	AutoNextEpisode bool     `json:"autoNextEpisode"`
}

// GetPlaybackPreferences returns the current user's playback preferences.
func (s *Service) GetPlaybackPreferences(ctx context.Context, userID string) (PlaybackPreferences, error) {
	if s.store == nil {
		return PlaybackPreferences{AudioLanguages: []string{}}, nil
	}

	prefs, err := s.store.GetPlaybackPreferences(ctx, userID)
	if err != nil {
		return PlaybackPreferences{}, fmt.Errorf("get playback preferences: %w", err)
	}

	if prefs.AudioLanguages == nil {
		prefs.AudioLanguages = []string{}
	}

	return prefs, nil
}

// PlaybackAudioLanguages returns normalized user audio language priority (may be empty).
func (s *Service) PlaybackAudioLanguages(ctx context.Context, userID string) ([]string, error) {
	prefs, err := s.GetPlaybackPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}

	return prefs.AudioLanguages, nil
}

// UpdatePlaybackPreferences stores playback preferences (audio languages + auto toggles).
func (s *Service) UpdatePlaybackPreferences(
	ctx context.Context,
	userID string,
	prefs PlaybackPreferences,
) (PlaybackPreferences, error) {
	normalized := NormalizePlaybackPreferences(prefs)

	if s.store == nil {
		return PlaybackPreferences{}, errPlaybackStoreUnavailable
	}

	err := s.store.SavePlaybackPreferences(ctx, userID, normalized)
	if err != nil {
		return PlaybackPreferences{}, fmt.Errorf("save playback preferences: %w", err)
	}

	return normalized, nil
}

// NormalizePlaybackPreferences trims/lowercases codes, drops empties, and de-duplicates
// while preserving order. An empty list disables audio-language preference.
func NormalizePlaybackPreferences(prefs PlaybackPreferences) PlaybackPreferences {
	langs := make([]string, 0, len(prefs.AudioLanguages))
	seen := make(map[string]struct{}, len(prefs.AudioLanguages))
	for _, raw := range prefs.AudioLanguages {
		lang := strings.ToLower(strings.TrimSpace(raw))
		if lang == "" {
			continue
		}
		if _, ok := seen[lang]; ok {
			continue
		}
		seen[lang] = struct{}{}
		langs = append(langs, lang)
	}

	return PlaybackPreferences{
		AudioLanguages:  langs,
		AutoSkipIntro:   prefs.AutoSkipIntro,
		AutoNextEpisode: prefs.AutoNextEpisode,
	}
}
