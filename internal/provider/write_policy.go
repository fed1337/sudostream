package provider

import (
	"context"
	"sudoStream/internal/metadata"
)

const bytesPerMB = 1 << 20

// FileWritePolicy maps a library's settings to the metadata file write policy.
func (s *Service) FileWritePolicy(ctx context.Context, libraryID string) (metadata.WritePolicy, error) {
	settings, err := s.GetSettings(ctx, libraryID)
	if err != nil {
		return metadata.WritePolicy{}, err
	}
	target := metadata.PatchTargetLibrary
	if settings.DialogWriteTarget == WriteTargetFile {
		target = metadata.PatchTargetFile
	}

	return metadata.WritePolicy{
		AllowFileWrites: settings.AllowFileWrites,
		DefaultTarget:   target,
		AsyncBytes:      int64(settings.RemuxAsyncMB) * bytesPerMB,
	}, nil
}
