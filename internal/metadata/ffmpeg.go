package metadata

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// fileTagUpdates maps patched field keys to ffmpeg -metadata tag pairs.
// Only user-editable tag fields are writable; technical stream fields
// (codecs, dimensions, duration, …) come from ffprobe and are skipped.
// A cleared field maps to an empty value, which removes the container tag.
func fileTagUpdates( //nolint:cyclop,funlen // explicit field-to-tag mapping mirrors ffprobe read keys
	patch map[string]*jsonValue,
	fields VideoFields,
) map[string]string {
	tags := map[string]string{}

	for key := range patch {
		switch key {
		case fieldTitle:
			tags["title"] = stringTagValue(fields.Title)
		case fieldSortTitle:
			tags["sort_name"] = stringTagValue(fields.SortTitle)
		case fieldOriginalTitle:
			tags["original_title"] = stringTagValue(fields.OriginalTitle)
		case fieldEpisodeTitle:
			tags["episode_title"] = stringTagValue(fields.EpisodeTitle)
		case fieldShow:
			tags["show"] = stringTagValue(fields.Show)
		case fieldSeason:
			tags["season_number"] = intTagValue(fields.Season)
		case fieldEpisode:
			// MP4 stores the episode number in episode_sort (tves). episode_id is a
			// code string ("S01E05") and is not the number.
			tags["episode_sort"] = intTagValue(fields.Episode)
		case fieldYear:
			tags["year"] = intTagValue(fields.Year)
		case fieldReleaseDate:
			tags["release_date"] = stringTagValue(fields.ReleaseDate)
		case fieldDescription:
			tags["description"] = stringTagValue(fields.Description)
		case fieldGenres:
			tags["genre"] = listTagValue(fields.Genres)
		case fieldDirectors:
			tags["director"] = listTagValue(fields.Directors)
		case fieldActors:
			tags["actor"] = listTagValue(fields.Actors)
		case fieldWriters:
			tags["writer"] = listTagValue(fields.Writers)
		case fieldProducers:
			tags["producer"] = listTagValue(fields.Producers)
		case fieldStudio:
			tags["studio"] = stringTagValue(fields.Studio)
		case fieldComposer:
			tags["composer"] = stringTagValue(fields.Composer)
		case fieldLanguage:
			tags["language"] = stringTagValue(fields.Language)
		case fieldCountry:
			tags["country"] = stringTagValue(fields.Country)
		case fieldContentRating:
			tags["content_rating"] = stringTagValue(fields.ContentRating)
		case fieldIMDBID:
			tags["imdb_id"] = stringTagValue(fields.IMDBID)
		case fieldTMDBID:
			tags["tmdb_id"] = stringTagValue(fields.TMDBID)
		}
	}

	applyContainerDateTag(tags, patch, fields)

	return tags
}

// applyContainerDateTag writes the MP4/AVI date atom. release_date wins when
// both year and release_date are in the same patch so map iteration cannot
// pick the value.
func applyContainerDateTag(
	tags map[string]string,
	patch map[string]*jsonValue,
	fields VideoFields,
) {
	if _, ok := patch[fieldReleaseDate]; ok {
		tags["date"] = stringTagValue(fields.ReleaseDate)

		return
	}

	if _, ok := patch[fieldYear]; ok {
		tags["date"] = intTagValue(fields.Year)
	}
}

func stringTagValue(value *string) string {
	if value == nil {
		return ""
	}

	return strings.TrimSpace(*value)
}

func intTagValue(value *int) string {
	if value == nil {
		return ""
	}

	return strconv.Itoa(*value)
}

func listTagValue(values []string) string {
	return strings.Join(values, ", ")
}

// WriteFileTags remuxes absPath with updated container tags using
// ffmpeg -c copy, writing to a temp file beside the source and renaming
// atomically on success. An empty tag value removes the container tag.
func WriteFileTags(ctx context.Context, absPath string, tags map[string]string) error {
	return WriteStreamEdits(ctx, absPath, tags, nil)
}

func rewriteContainer(ctx context.Context, absPath string, info os.FileInfo, extra []string) error {
	tempPath, err := tempOutputPath(absPath)
	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(tempPath) }()
	args := append([]string{"-y", "-loglevel", "error", "-i", absPath}, extra...)
	args = append(args, tempPath)

	output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf(
			"%w: ffmpeg %s: %s",
			ErrFileWriteFailed,
			filepath.Base(absPath),
			strings.TrimSpace(string(output)),
		)
	}
	if mp4FamilyPath(absPath) {
		err = carryMP4Freeform(absPath, tempPath)
		if err != nil {
			return err
		}
	}

	return commitTagRewrite(ctx, absPath, tempPath, info)
}

func commitTagRewrite(ctx context.Context, absPath, tempPath string, info os.FileInfo) error {
	mtime := time.Now()
	if mtime.Unix() <= info.ModTime().Unix() {
		mtime = time.Unix(info.ModTime().Unix()+1, 0)
	}

	err := os.Chtimes(tempPath, mtime, mtime)
	if err != nil {
		return fmt.Errorf("%w: update rewrite timestamp: %w", ErrFileWriteFailed, err)
	}

	err = os.Chmod(tempPath, info.Mode().Perm())
	if err != nil {
		return fmt.Errorf("%w: preserve permissions: %w", ErrFileWriteFailed, err)
	}

	err = ctx.Err()
	if err != nil {
		return fmt.Errorf("tag write canceled: %w", err)
	}

	err = os.Rename(tempPath, absPath)
	if err != nil {
		return fmt.Errorf("%w: replace %s: %w", ErrFileWriteFailed, filepath.Base(absPath), err)
	}

	return nil
}

func checkRewriteSpace(dir string, size int64) error {
	var stat syscall.Statfs_t
	err := syscall.Statfs(dir, &stat)
	if err != nil {
		return fmt.Errorf("%w: check free space: %w", ErrFileWriteFailed, err)
	}
	if size <= 0 || stat.Bsize <= 0 {
		return nil
	}

	block := uint64(stat.Bsize)
	need := uint64(size) / block
	if uint64(size)%block != 0 {
		need++
	}
	if need > stat.Bavail {
		return fmt.Errorf("%w: rewrite needs %d bytes: %w", ErrFileWriteFailed, size, syscall.ENOSPC)
	}

	return nil
}

// tempOutputPath reserves a unique temp file beside absPath keeping the
// container extension so ffmpeg selects the same muxer.
func tempOutputPath(absPath string) (string, error) {
	dir := filepath.Dir(absPath)
	ext := filepath.Ext(absPath)
	base := strings.TrimSuffix(filepath.Base(absPath), ext)

	temp, err := os.CreateTemp(dir, "."+base+".tagwrite-*"+ext)
	if err != nil {
		return "", fmt.Errorf("create temp output: %w", err)
	}

	tempPath := temp.Name()
	_ = temp.Close()

	return tempPath, nil
}
