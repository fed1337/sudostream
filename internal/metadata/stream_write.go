package metadata

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// WriteStreamEdits remuxes absPath once with container tags plus stream
// title, language, and disposition edits. Matroska files use WriteMKVTags.
func WriteStreamEdits(ctx context.Context, absPath string, tags map[string]string, edits []TrackEdit) error {
	extra := streamEditArgs(edits)
	if len(extra) == 0 && len(tags) == 0 {
		return nil
	}

	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("%w: stat source: %w", ErrFileWriteFailed, err)
	}
	err = checkRewriteSpace(filepath.Dir(absPath), info.Size())
	if err != nil {
		return err
	}

	args := []string{"-map", "0", "-c", "copy"}
	for _, key := range slices.Sorted(maps.Keys(tags)) {
		args = append(args, "-metadata", key+"="+tags[key])
	}

	return rewriteContainer(ctx, absPath, info, append(args, extra...))
}

func streamEditArgs(edits []TrackEdit) []string {
	args := make([]string, 0, len(edits)*4) //nolint:mnd // title, language, and disposition pairs
	for _, edit := range edits {
		spec := fmt.Sprintf("s:%d", edit.Index)
		if edit.Title != nil {
			// MP4 keeps the track label in the handler name; title alone is dropped.
			args = append(args, "-metadata:"+spec, "title="+*edit.Title, "-metadata:"+spec, "handler_name="+*edit.Title)
		}
		if edit.Language != nil {
			args = append(args, "-metadata:"+spec, "language="+*edit.Language)
		}
		if edit.Default != nil || edit.Forced != nil {
			args = append(args, "-disposition:"+spec, dispositionValue(edit))
		}
	}

	return args
}

func dispositionValue(edit TrackEdit) string {
	var flags []string
	if edit.Default != nil && *edit.Default {
		flags = append(flags, "default")
	}
	if edit.Forced != nil && *edit.Forced {
		flags = append(flags, "forced")
	}
	if len(flags) == 0 {
		return "0"
	}

	return strings.Join(flags, "+")
}
