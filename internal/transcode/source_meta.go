package transcode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
)

const (
	sourceMetaMarker       = ".source_meta.json"
	defaultAudioTrackLabel = "Default"
	defaultStubBandwidth   = 1400000
	// hlsCodecsAttr advertises H.264 High + AAC-LC; every rendition is normalized to these.
	hlsCodecsAttr = "avc1.640028,mp4a.40.2"
)

var (
	// ErrSourceMetaUnavailable is returned when cached probe metadata is missing.
	ErrSourceMetaUnavailable = errors.New("source metadata unavailable")
	// ErrQualityNotAvailable is returned when the requested ladder rung does not exist.
	ErrQualityNotAvailable = errors.New("quality not available for source")
	// ErrSegmentOutOfRange is returned for segment indexes beyond the media timeline.
	ErrSegmentOutOfRange = errors.New("segment index out of range")
)

// SourceMeta caches the probe results that drive playlist generation.
//
// Everything needed to publish the full HLS timeline lives here, so playlists are pure
// arithmetic over Segments and no ffmpeg run is required before playback can start.
type SourceMeta struct {
	Height          int              `json:"height"`
	Width           int              `json:"width,omitempty"`
	DurationSeconds float64          `json:"durationSeconds,omitempty"`
	FrameRate       float64          `json:"frameRate,omitempty"`
	VideoCodec      string           `json:"videoCodec,omitempty"`
	PackagingMode   PackagingMode    `json:"packagingMode,omitempty"`
	PixFmt          string           `json:"pixFmt,omitempty"`
	ColorTransfer   string           `json:"colorTransfer,omitempty"`
	ColorPrimaries  string           `json:"colorPrimaries,omitempty"`
	ColorSpace      string           `json:"colorSpace,omitempty"`
	AudioStreams    []AudioStream    `json:"audioStreams,omitempty"`
	SubtitleStreams []SubtitleStream `json:"subtitleStreams,omitempty"`
	// Chapters are container chapter atoms for any video (film, series, other); not series S/E.
	Chapters []ChapterInfo `json:"chapters"`
	Segments []float64     `json:"segments,omitempty"`
	// VideoPeakBitrate / VideoAverageBitrate (bits/s) describe the source video stream, which
	// the stream-copied rung serves unchanged.
	VideoPeakBitrate    int64 `json:"videoPeakBitrate,omitempty"`
	VideoAverageBitrate int64 `json:"videoAverageBitrate,omitempty"`
}

// NeedsToneMap reports whether segment encodes must apply HDR→SDR conversion.
func (m SourceMeta) NeedsToneMap() bool {
	return needsToneMap(m.ColorTransfer, m.ColorPrimaries, m.PixFmt)
}

// AudioTracks maps probed audio streams to the client track list.
func (m SourceMeta) AudioTracks() []TrackInfo {
	return m.AudioTracksWithDefault(0)
}

// AudioTracksWithDefault marks one track as the default for the player/HLS UI.
func (m SourceMeta) AudioTracksWithDefault(defaultIndex int) []TrackInfo {
	if len(m.AudioStreams) == 0 {
		return []TrackInfo{{ID: "0", Label: defaultAudioTrackLabel, Default: true}}
	}

	if defaultIndex < 0 || defaultIndex >= len(m.AudioStreams) {
		defaultIndex = 0
	}

	tracks := make([]TrackInfo, 0, len(m.AudioStreams))
	for index, stream := range m.AudioStreams {
		tracks = append(tracks, TrackInfo{
			ID:      strconv.Itoa(index),
			Label:   stream.Label,
			Default: index == defaultIndex,
		})
	}

	return tracks
}

// Qualities lists ladder rungs available for the source.
func (m SourceMeta) Qualities() []QualityInfo {
	heights := LadderHeights(m.Height)
	qualities := make([]QualityInfo, 0, len(heights))

	for _, height := range heights {
		qualities = append(qualities, QualityInfo{
			Height: height,
			Label:  formatQualityLabel(height),
		})
	}

	return qualities
}

// SegmentCount returns the number of segments on the shared timeline.
func (m SourceMeta) SegmentCount() int {
	return len(m.Segments)
}

// copiesVideoAt reports whether the rung at height stream-copies the source video.
func (m SourceMeta) copiesVideoAt(height int) bool {
	return m.PackagingMode == PackagingRemux && height == m.Height
}

// sourceMetaFromProbe builds cache metadata, including the shared segment table.
//
// packets must already be on the normalized timeline (PacketIndex.normalized).
func sourceMetaFromProbe(source SourceInfo, packets PacketIndex) SourceMeta {
	packaging := PackagingTranscode
	if RemuxEligible(source) {
		packaging = PackagingRemux
	}

	segments := SegmentTable(packets.Keyframes, source.DurationSeconds, SegmentTargetSeconds)

	peak, average := packets.segmentBitrates(segments)
	if peak <= 0 && source.Bitrate > 0 {
		peak, average = source.Bitrate, source.Bitrate
	}

	meta := SourceMeta{
		Height:          source.Height,
		Width:           source.Width,
		DurationSeconds: source.DurationSeconds,
		FrameRate:       source.FrameRate,
		VideoCodec:      source.VideoCodec,
		PackagingMode:   packaging,
		PixFmt:          source.PixFmt,
		ColorTransfer:   source.ColorTransfer,
		ColorPrimaries:  source.ColorPrimaries,
		ColorSpace:      source.ColorSpace,
		AudioStreams:    source.AudioStreams,
		SubtitleStreams: source.SubtitleStreams,
		Chapters:        source.Chapters,
		Segments:        segments,

		VideoPeakBitrate:    peak,
		VideoAverageBitrate: average,
	}
	if meta.Chapters == nil {
		meta.Chapters = []ChapterInfo{}
	}

	return meta
}

// WriteSourceMeta persists probe results beside the transcode cache.
func WriteSourceMeta(outDir string, meta SourceMeta) error {
	raw, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("marshal source meta: %w", err)
	}

	//nolint:mnd // permissions
	err = os.WriteFile(filepath.Join(outDir, sourceMetaMarker), raw, 0o600)
	if err != nil {
		return fmt.Errorf("write source meta: %w", err)
	}

	return nil
}

// ReadSourceMeta loads the cached probe summary when present.
func ReadSourceMeta(outDir string) (SourceMeta, bool) {
	raw, err := os.ReadFile(filepath.Join(outDir, sourceMetaMarker))
	if err != nil {
		return SourceMeta{}, false
	}

	var meta SourceMeta

	err = json.Unmarshal(raw, &meta)
	if err != nil || len(meta.Segments) == 0 {
		return SourceMeta{}, false
	}

	return meta, true
}

// ProbeAndPublish probes a source and writes every playlist for it.
//
// This is the whole "make it playable" step: after it returns the client has a complete,
// seekable VOD timeline for every rung, audio track and subtitle track, with zero media
// encoded. Segments are produced later, on request.
//
// Equal-length segments are published first so playback is not blocked on a full packet
// scan. Keyframe/bitrate refinement runs asynchronously and rewrites playlists only when
// no segments have been produced yet.
func ProbeAndPublish(ctx context.Context, outDir, mediaPath string) (SourceMeta, error) {
	source, err := ProbeSource(ctx, mediaPath)
	if err != nil {
		return SourceMeta{}, err
	}

	return PublishSource(ctx, outDir, mediaPath, source)
}

// PublishSource writes the HLS timeline from a probe that was already stored.
// It does not run ffprobe. Keyframe refinement still scans packets later.
func PublishSource(ctx context.Context, outDir, mediaPath string, source SourceInfo) (SourceMeta, error) {
	meta := sourceMetaFromProbe(source, PacketIndex{})
	if len(meta.Segments) == 0 {
		return SourceMeta{}, fmt.Errorf(
			"%w: no timeline for %s",
			ErrSourceMetaUnavailable,
			mediaPath,
		)
	}

	err := WriteSourceMeta(outDir, meta)
	if err != nil {
		return SourceMeta{}, err
	}

	err = PublishPlaylists(outDir, meta)
	if err != nil {
		return SourceMeta{}, err
	}

	go refineKeyframesAsync(context.WithoutCancel(ctx), outDir, mediaPath, source)

	return meta, nil
}

// refineKeyframesAsync probes packet keyframes and, when still useful, rewrites the
// timeline + playlists. Keyframes are always cached for copy-run seeks even if the
// segment table is left alone.
func refineKeyframesAsync(ctx context.Context, outDir, mediaPath string, source SourceInfo) {
	defer markKeyframeRefineDone(outDir)

	packets, kfErr := ProbeVideoPackets(ctx, mediaPath)
	if kfErr != nil {
		slog.Warn("keyframe probe skipped",
			slog.String("path", mediaPath),
			slog.String("error", kfErr.Error()),
		)

		return
	}

	packets = packets.normalized(source.StartSeconds)
	if len(packets.Keyframes) == 0 {
		return
	}

	writeErr := WriteKeyframes(outDir, packets.Keyframes)
	if writeErr != nil {
		slog.Warn("keyframe cache write failed",
			slog.String("path", mediaPath),
			slog.String("error", writeErr.Error()),
		)
	}

	if hasProducedSegments(outDir) {
		return
	}

	refined := sourceMetaFromProbe(source, packets)
	if len(refined.Segments) == 0 {
		return
	}

	err := WriteSourceMeta(outDir, refined)
	if err != nil {
		slog.Warn("keyframe timeline rewrite failed",
			slog.String("path", mediaPath),
			slog.String("error", err.Error()),
		)

		return
	}

	err = PublishPlaylists(outDir, refined)
	if err != nil {
		slog.Warn("keyframe playlist rewrite failed",
			slog.String("path", mediaPath),
			slog.String("error", err.Error()),
		)
	}
}

// hasProducedSegments reports whether any HLS media segment already exists under outDir.
func hasProducedSegments(outDir string) bool {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return true
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		variantEntries, readErr := os.ReadDir(filepath.Join(outDir, entry.Name()))
		if readErr != nil {
			continue
		}

		for _, file := range variantEntries {
			if file.IsDir() {
				continue
			}
			if _, ok := SegmentIndexFromName(file.Name()); ok {
				return true
			}
		}
	}

	return false
}

// PublishPlaylists writes the master plus every media playlist from the segment table.
func PublishPlaylists(outDir string, meta SourceMeta) error {
	media := BuildMediaPlaylist(meta.Segments)

	for _, height := range LadderHeights(meta.Height) {
		err := writePlaylistFile(filepath.Join(outDir, VariantDir(height), mediaPlaylist), media)
		if err != nil {
			return err
		}
	}

	for index := range meta.AudioStreams {
		err := writePlaylistFile(filepath.Join(outDir, AudioDir(index), mediaPlaylist), media)
		if err != nil {
			return err
		}
	}

	master := BuildMasterPlaylist(meta, listPackagedSubtitleTracks(outDir))

	return writePlaylistFile(filepath.Join(outDir, masterPlaylistName), master)
}

func writePlaylistFile(path string, body []byte) error {
	//nolint:mnd // permissions
	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		return fmt.Errorf("mkdir playlist dir: %w", err)
	}

	//nolint:mnd // permissions
	err = os.WriteFile(path, body, 0o600)
	if err != nil {
		return fmt.Errorf("write playlist %s: %w", filepath.Base(path), err)
	}

	return nil
}
