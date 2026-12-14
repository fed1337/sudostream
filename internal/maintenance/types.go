package maintenance

import (
	"errors"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

// Action identifiers for maintenance jobs.
const (
	ActionLibrariesScan = "libraries.scan"
	ActionMetadataScan  = "metadata.scan"
	// ActionMetadataRemap rebuilds canonical fields from stored raw tags.
	ActionMetadataRemap      = "metadata.remap"
	ActionThumbnailsWarm     = "thumbnails.warm"
	ActionPlaybackCachePurge = "playback.cache.purge"
	// ActionProvidersMetadata runs the metadata provider task for a library.
	ActionProvidersMetadata = "providers.metadata"
	// ActionProvidersPosters runs the poster provider task for a library.
	ActionProvidersPosters = "providers.posters"
	// ActionProvidersSubtitles runs the subtitle provider task for a library.
	ActionProvidersSubtitles = "providers.subtitles"
	// ActionPlaybackSkipDetect runs offline intro audio fingerprinting.
	ActionPlaybackSkipDetect = "playback.skip.detect"
)

// Trigger identifies how a run was started.
const (
	TriggerManual   = "manual"
	TriggerSchedule = "schedule"
)

// Run status values.
const (
	StatusRunning  = "running"
	StatusSuccess  = "success"
	StatusFailed   = "failed"
	StatusSkipped  = "skipped"
	StatusCanceled = "canceled"
)

// PurgeUnusedMinutes is how long an HLS cache package must be unused (and not present
// in live jobs/sessions) before playback.cache.purge may delete it.
const PurgeUnusedMinutes = 15

// ConfigKeyUnusedMinutes is reported in purge run summaries (not admin-configurable).
const ConfigKeyUnusedMinutes = "unusedMinutes"

var (
	// ErrConflict is returned when the same action+library is already running.
	ErrConflict = errors.New("maintenance action already running")
	// ErrInvalidCron is returned when a cron expression cannot be parsed.
	ErrInvalidCron = errors.New("invalid cron expression")
	// ErrLibraryRequired is returned when a per-library action lacks libraryID.
	ErrLibraryRequired = errors.New("libraryId required for this action")
	// ErrInvalidAction is returned for unknown action keys.
	ErrInvalidAction = errors.New("invalid maintenance action")
	// ErrNotFound is returned when a schedule or run is missing.
	ErrNotFound = errors.New("maintenance record not found")
	// ErrNotRunning is returned when Cancel targets a finished or non-running run.
	ErrNotRunning = errors.New("maintenance run is not running")
)

// Schedule is a persisted cron schedule for one action (optionally per library).
type Schedule struct {
	ID        string         `json:"id"`
	Action    string         `json:"action"`
	LibraryID *string        `json:"libraryId,omitempty"`
	Cron      string         `json:"cron"`
	Enabled   bool           `json:"enabled"`
	Config    map[string]any `json:"config,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// ScheduleInput is an admin PATCH body for upserting a schedule.
type ScheduleInput struct {
	Action    string         `json:"action"`
	LibraryID *string        `json:"libraryId,omitempty"`
	Cron      string         `json:"cron"`
	Enabled   bool           `json:"enabled"`
	Config    map[string]any `json:"config,omitempty"`
}

// Run is one execution of a maintenance action.
type Run struct {
	ID          string         `json:"id"`
	Action      string         `json:"action"`
	LibraryID   *string        `json:"libraryId,omitempty"`
	LibraryName string         `json:"libraryName,omitempty"`
	Trigger     string         `json:"trigger"`
	Status      string         `json:"status"`
	StartedAt   time.Time      `json:"startedAt"`
	FinishedAt  *time.Time     `json:"finishedAt,omitempty"`
	Summary     map[string]any `json:"summary,omitempty"`
}

// ActionStatus combines schedule + latest run for API responses.
type ActionStatus struct {
	Action    string    `json:"action"`
	Schedule  *Schedule `json:"schedule,omitempty"`
	LatestRun *Run      `json:"latestRun,omitempty"`
	Running   bool      `json:"running"`
}

// cronParser is the 5-field standard parser (minute hour dom month dow).
//
//nolint:gochecknoglobals // shared parser
var cronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)

// IsGlobalAction reports whether action has no library scope.
func IsGlobalAction(action string) bool {
	switch action {
	case ActionLibrariesScan, ActionPlaybackCachePurge:
		return true
	default:
		return false
	}
}

// IsLibraryAction reports whether action requires a library ID.
func IsLibraryAction(action string) bool {
	switch action {
	case ActionMetadataScan, ActionMetadataRemap, ActionThumbnailsWarm,
		ActionProvidersMetadata, ActionProvidersPosters, ActionProvidersSubtitles,
		ActionPlaybackSkipDetect:
		return true
	default:
		return false
	}
}

// ValidAction reports whether action is a known catalog key.
func ValidAction(action string) bool {
	return IsGlobalAction(action) || IsLibraryAction(action)
}

// ValidateCron parses a 5-field cron expression. Empty cron is allowed (manual-only).
func ValidateCron(expr string) error {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return nil
	}

	_, err := cronParser.Parse(expr)
	if err != nil {
		return ErrInvalidCron
	}

	return nil
}

// LockKey builds the in-process lock key for an action+library pair.
func LockKey(action string, libraryID string) string {
	return action + "|" + libraryID
}
