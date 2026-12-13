package metadata

import (
	"context"
	"strings"
	"time"
)

// StoredProbe returns original probe data matching the current file stat.
func (s *Service) StoredProbe(ctx context.Context, path string, mtime time.Time, size int64) (VideoFields, bool) {
	if s == nil || s.access == nil || s.store == nil {
		return VideoFields{}, false
	}
	path = normalizeMediaPath(path)
	library, _, err := s.libraryForPath(ctx, path)
	if err != nil {
		return VideoFields{}, false
	}
	row, err := s.store.Get(ctx, library.ID, path)
	if err != nil || !row.matchesProbe(mtime, size) {
		return VideoFields{}, false
	}

	return row.Original, true
}

func (row Row) matchesProbe(mtime time.Time, size int64) bool {
	if row.ProbedAt == nil || row.FileSize == nil || row.FileMtime == nil {
		return false
	}

	return *row.FileSize == size && row.FileMtime.UnixMicro() == mtime.UnixMicro()
}

const (
	streamVideo    = "video"
	streamAudio    = "audio"
	streamSubtitle = "subtitle"

	// HDR10 is PQ transfer (smpte2084) without Dolby Vision.
	HDR10 = "hdr10"
	// HDRHLG is HLG transfer.
	HDRHLG = "hlg"
	// HDRDoVi is Dolby Vision.
	HDRDoVi = "dovi"
)

// MediaStream is one probed elementary stream.
//
//nolint:tagliatelle // Canonical JSON stays snake_case.
type MediaStream struct {
	Index           int    `json:"index"`
	Type            string `json:"type"`
	Codec           string `json:"codec,omitempty"`
	Profile         string `json:"profile,omitempty"`
	PixFmt          string `json:"pix_fmt,omitempty"`
	BitDepth        *int   `json:"bit_depth,omitempty"`
	Width           *int   `json:"width,omitempty"`
	Height          *int   `json:"height,omitempty"`
	FPS             string `json:"fps,omitempty"`
	HDR             string `json:"hdr,omitempty"`
	Channels        *int   `json:"channels,omitempty"`
	Layout          string `json:"layout,omitempty"`
	Language        string `json:"language,omitempty"`
	Title           string `json:"title,omitempty"`
	Default         bool   `json:"default,omitempty"`
	Forced          bool   `json:"forced,omitempty"`
	HearingImpaired bool   `json:"hearing_impaired,omitempty"`
	Commentary      bool   `json:"commentary,omitempty"`
	ColorTransfer   string `json:"color_transfer,omitempty"`
	ColorPrimaries  string `json:"color_primaries,omitempty"`
	ColorSpace      string `json:"color_space,omitempty"`
}

// MediaChapter is one container chapter.
type MediaChapter struct {
	Start float64 `json:"start"`
	End   float64 `json:"end,omitempty"`
	Title string  `json:"title,omitempty"`
}

func hdrLabel(codec, transfer string, sideDataTypes []string) string {
	for _, kind := range sideDataTypes {
		folded := strings.ToLower(kind)
		if strings.Contains(folded, "dovi") || strings.Contains(folded, "dolby vision") {
			return HDRDoVi
		}
	}

	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "dvhe", "dvh1", "dvav", "dav1":
		return HDRDoVi
	}

	switch strings.ToLower(strings.TrimSpace(transfer)) {
	case "smpte2084", "smpte2084_pq":
		return HDR10
	case "arib-std-b67":
		return HDRHLG
	default:
		return ""
	}
}

func cloneStreams(streams []MediaStream) []MediaStream {
	if len(streams) == 0 {
		return nil
	}

	return append([]MediaStream(nil), streams...)
}

func cloneChapters(chapters []MediaChapter) []MediaChapter {
	if len(chapters) == 0 {
		return nil
	}

	return append([]MediaChapter(nil), chapters...)
}

func bitDepthFromProbe(bitsPerRaw, pixFmt string) *int {
	if depth, ok := parseIntTag(strings.TrimSpace(bitsPerRaw)); ok && depth > 0 {
		return &depth
	}

	pixFmt = strings.ToLower(pixFmt)
	for _, marker := range []string{"p012", "12", "p010", "10"} {
		if strings.Contains(pixFmt, marker) {
			depth := 10
			if strings.Contains(marker, "12") {
				depth = 12
			}

			return &depth
		}
	}

	return nil
}
