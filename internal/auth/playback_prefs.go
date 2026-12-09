package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var errPlaybackStoreUnavailable = errors.New("auth store unavailable")

// SubtitleMode controls how the player applies per-user caption preferences.
type SubtitleMode string

const (
	// SubtitleModeOff leaves file / container caption defaults alone.
	SubtitleModeOff SubtitleMode = "off"
	// SubtitleModeForceOff hides captions even when the file enables a track.
	SubtitleModeForceOff SubtitleMode = "forceOff"
	// SubtitleModePrefer enables captions from the language priority list when a
	// match exists; otherwise leaves the file default alone.
	SubtitleModePrefer SubtitleMode = "prefer"
)

// PlaybackPreferences holds per-user playback defaults (E-28 + E-45 + subtitle prefs).
type PlaybackPreferences struct {
	AudioLanguages    []string     `json:"audioLanguages"`
	AutoSkipIntro     bool         `json:"autoSkipIntro"`
	AutoNextEpisode   bool         `json:"autoNextEpisode"`
	SubtitleMode      SubtitleMode `json:"subtitleMode"`
	SubtitleLanguages []string     `json:"subtitleLanguages"`
}

// GetPlaybackPreferences returns the current user's playback preferences.
func (s *Service) GetPlaybackPreferences(ctx context.Context, userID string) (PlaybackPreferences, error) {
	if s.store == nil {
		return defaultPlaybackPreferences(), nil
	}

	prefs, err := s.store.GetPlaybackPreferences(ctx, userID)
	if err != nil {
		return PlaybackPreferences{}, fmt.Errorf("get playback preferences: %w", err)
	}

	return NormalizePlaybackPreferences(prefs), nil
}

// PlaybackAudioLanguages returns normalized user audio language priority (may be empty).
func (s *Service) PlaybackAudioLanguages(ctx context.Context, userID string) ([]string, error) {
	prefs, err := s.GetPlaybackPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}

	return prefs.AudioLanguages, nil
}

// UpdatePlaybackPreferences stores playback preferences (audio/subtitle languages + toggles).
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

func defaultPlaybackPreferences() PlaybackPreferences {
	return PlaybackPreferences{
		AudioLanguages:    []string{},
		SubtitleLanguages: []string{},
		SubtitleMode:      SubtitleModeOff,
	}
}

// NormalizePlaybackPreferences trims/lowercases codes, drops empties, and de-duplicates
// while preserving order. Empty audio/subtitle lists leave file defaults for that preference.
func NormalizePlaybackPreferences(prefs PlaybackPreferences) PlaybackPreferences {
	return PlaybackPreferences{
		AudioLanguages:    normalizeLanguageList(prefs.AudioLanguages),
		AutoSkipIntro:     prefs.AutoSkipIntro,
		AutoNextEpisode:   prefs.AutoNextEpisode,
		SubtitleMode:      normalizeSubtitleMode(prefs.SubtitleMode),
		SubtitleLanguages: normalizeLanguageList(prefs.SubtitleLanguages),
	}
}

func normalizeSubtitleMode(mode SubtitleMode) SubtitleMode {
	switch mode {
	case SubtitleModeOff, SubtitleModeForceOff, SubtitleModePrefer:
		return mode
	default:
		return SubtitleModeOff
	}
}

func normalizeLanguageList(raw []string) []string {
	langs := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, item := range raw {
		lang := strings.ToLower(strings.TrimSpace(item))
		if lang == "" {
			continue
		}
		if _, ok := seen[lang]; ok {
			continue
		}
		seen[lang] = struct{}{}
		langs = append(langs, lang)
	}

	return langs
}
