package metadata

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
	"sudoStream/internal/observability"
	"time"
)

// ActionMetadataWrite is the maintenance run action for background file writes.
const ActionMetadataWrite = "metadata.write"

const (
	writeModeInline = "inline"
	writeModeJob    = "job"
)

var (
	// ErrFileWritesDisabled is returned when the library does not allow file rewrites.
	ErrFileWritesDisabled = errors.New("file writes are disabled for this library")
	// ErrWriteJobsUnavailable is returned when no background job runner is wired.
	ErrWriteJobsUnavailable = errors.New("background file writes are unavailable")
)

// WritePolicy is a library's file write setting.
type WritePolicy struct {
	AllowFileWrites bool
	// DefaultTarget is the dialog's preselected destination.
	DefaultTarget PatchTarget
	// AsyncBytes moves remuxes of larger files to a background job; 0 keeps them inline.
	AsyncBytes int64
}

// WritePolicySource loads a library's write policy.
type WritePolicySource interface {
	FileWritePolicy(ctx context.Context, libraryID string) (WritePolicy, error)
}

// JobRunner runs a task in the background as a maintenance run and returns its run ID.
type JobRunner interface {
	RunTask(
		ctx context.Context,
		action, libraryID, key string,
		task func(ctx context.Context) (map[string]any, error),
	) (string, error)
}

// SetFileWrites wires the library write policy and the background job runner.
func (s *Service) SetFileWrites(policy WritePolicySource, jobs JobRunner) {
	if s == nil {
		return
	}
	s.policy = policy
	s.jobs = jobs
}

// WriteJob saves the edit to the library, then writes it to the file in a
// background maintenance run. The response carries the run ID.
func (s *Service) WriteJob(
	ctx context.Context,
	rawPath string,
	request PatchRequest,
	userID string,
) (MetadataResponse, error) {
	if s == nil || s.access == nil || s.store == nil {
		return MetadataResponse{}, ErrServiceUnavailable
	}
	if s.jobs == nil {
		return MetadataResponse{}, ErrWriteJobsUnavailable
	}
	write, err := s.prepareFileWrite(ctx, rawPath, request.Fields, request.Tracks, FormatUserOverriddenBy(userID))
	if err != nil {
		return MetadataResponse{}, err
	}

	return s.startWriteJob(ctx, write)
}

func defaultWritePolicy() WritePolicy {
	return WritePolicy{AllowFileWrites: true, DefaultTarget: PatchTargetLibrary}
}

func (s *Service) writePolicy(ctx context.Context, libraryID string) (WritePolicy, error) {
	if s.policy == nil {
		return defaultWritePolicy(), nil
	}
	policy, err := s.policy.FileWritePolicy(ctx, libraryID)
	if err != nil {
		return WritePolicy{}, fmt.Errorf("load write policy: %w", err)
	}

	return policy, nil
}

// fileWrite is one prepared file edit: what to write and how to reconcile the DB after.
type fileWrite struct {
	library      access.Library
	relPath      string
	absPath      string
	scheme       string
	tags         map[string]string
	fields       VideoFields
	tracks       []TrackEdit
	override     StoredOverride
	patch        map[string]*jsonValue
	overriddenBy string
	policy       WritePolicy
}

func (s *Service) prepareFileWrite(
	ctx context.Context,
	rawPath string,
	patch map[string]*jsonValue,
	tracks []TrackEdit,
	overriddenBy string,
) (fileWrite, error) {
	if s.media == nil {
		return fileWrite{}, ErrFileTargetUnsupported
	}
	relPath := normalizeMediaPath(rawPath)
	if relPath == "" {
		return fileWrite{}, mediafs.ErrInvalidPath
	}
	if !s.isVideoMediaPath(relPath) {
		return fileWrite{}, ErrNotVideo
	}
	library, _, err := s.libraryForPath(ctx, relPath)
	if err != nil {
		return fileWrite{}, err
	}
	policy, err := s.writePolicy(ctx, library.ID)
	if err != nil {
		return fileWrite{}, err
	}
	if !policy.AllowFileWrites {
		return fileWrite{}, ErrFileWritesDisabled
	}

	current, override, err := s.storedLayers(ctx, library.ID, relPath)
	if err != nil {
		return fileWrite{}, err
	}
	updated, err := ApplyPatchFields(StoredOverride{VideoFields: current}, patch)
	if err != nil {
		return fileWrite{}, err
	}
	absPath, err := s.media.FilePath(relPath)
	if err != nil {
		return fileWrite{}, fmt.Errorf("resolve media file: %w", err)
	}

	return fileWrite{
		library:      library,
		relPath:      relPath,
		absPath:      absPath,
		scheme:       current.ProbeScheme,
		tags:         fileTagUpdates(patch, updated.VideoFields),
		fields:       updated.VideoFields,
		tracks:       tracks,
		override:     override,
		patch:        patch,
		overriddenBy: overriddenBy,
		policy:       policy,
	}, nil
}

func (s *Service) storedLayers(ctx context.Context, libraryID, relPath string) (VideoFields, StoredOverride, error) {
	row, err := s.store.Get(ctx, libraryID, relPath)
	if errors.Is(err, ErrNotFound) {
		return VideoFields{}, StoredOverride{}, nil
	}
	if err != nil {
		return VideoFields{}, StoredOverride{}, fmt.Errorf("load metadata: %w", err)
	}

	return row.Original, row.Override, nil
}

// runsInBackground reports whether a user edit remuxes a file above the library threshold.
// mkvpropedit edits in place and stays inline; provider writes already run in a job.
func (s *Service) runsInBackground(write fileWrite) bool {
	if s.jobs == nil || write.policy.AsyncBytes <= 0 || matroskaFile(write.scheme, write.absPath) ||
		!strings.HasPrefix(write.overriddenBy, overriddenByUserPrefix) {
		return false
	}
	info, err := os.Stat(write.absPath)

	return err == nil && info.Size() > write.policy.AsyncBytes
}

func (s *Service) startWriteJob(ctx context.Context, write fileWrite) (MetadataResponse, error) {
	saved, err := ApplyPatchFields(write.override, write.patch)
	if err != nil {
		return MetadataResponse{}, err
	}
	err = s.store.UpdateOverride(ctx, write.library.ID, write.relPath, saved, time.Now().UTC(), write.overriddenBy)
	if err != nil {
		return MetadataResponse{}, fmt.Errorf("update override metadata: %w", err)
	}

	runID, err := s.jobs.RunTask(ctx, ActionMetadataWrite, write.library.ID, write.relPath,
		func(jobCtx context.Context) (map[string]any, error) {
			_, override, loadErr := s.storedLayers(jobCtx, write.library.ID, write.relPath)
			if loadErr != nil {
				return nil, loadErr
			}
			write.override = override
			libraryOnly, writeErr := s.runFileWrite(jobCtx, write, writeModeJob)

			return map[string]any{"path": write.relPath, "libraryOnly": libraryOnly}, writeErr
		})
	if err != nil {
		return MetadataResponse{}, fmt.Errorf("start file write job: %w", err)
	}

	response, err := s.Get(ctx, write.relPath)
	if err != nil {
		return MetadataResponse{}, err
	}
	response.JobID = runID

	return response, nil
}

// runFileWrite writes the container, re-probes, and keeps unstored keys in the library.
func (s *Service) runFileWrite(ctx context.Context, write fileWrite, mode string) ([]string, error) {
	start := time.Now()
	writer := fileWriterName(write.scheme, write.absPath)
	err := s.writeContainer(ctx, write.absPath, write.scheme, write.tags, write.fields, write.tracks)
	if err == nil {
		var libraryOnly []string
		libraryOnly, err = s.persistAfterFileWrite(
			ctx, write.library.ID, write.library.Type, write.relPath, write.absPath,
			write.override, write.patch, write.fields, write.overriddenBy,
		)
		if err == nil {
			observability.RecordMetadataFileWrite(writer, mode, "success", time.Since(start))
			slog.Info("metadata file written",
				slog.String("action", "metadata.write"),
				slog.String("library_id", write.library.ID),
				slog.String("path", write.relPath),
				slog.String("writer", writer),
				slog.String("mode", mode),
				slog.Int("library_only", len(libraryOnly)),
				slog.Duration("duration", time.Since(start)),
			)

			return libraryOnly, nil
		}
	}

	observability.RecordMetadataFileWrite(writer, mode, "error", time.Since(start))
	slog.Warn("metadata file write failed",
		slog.String("action", "metadata.write"),
		slog.String("library_id", write.library.ID),
		slog.String("path", write.relPath),
		slog.String("writer", writer),
		slog.String("mode", mode),
		slog.String("error", err.Error()),
	)

	return nil, err
}

func fileWriterName(scheme, absPath string) string {
	if matroskaFile(scheme, absPath) {
		return "mkvpropedit"
	}

	return "ffmpeg"
}
