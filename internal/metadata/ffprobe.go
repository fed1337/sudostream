package metadata

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const yearPrefixLength = 4

type ffprobeOutput struct {
	Format  ffprobeFormat   `json:"format"`
	Streams []ffprobeStream `json:"streams"`
}

type ffprobeFormat struct {
	FormatName string            `json:"format_name"` //nolint:tagliatelle // ffprobe JSON
	Duration   string            `json:"duration"`
	BitRate    string            `json:"bit_rate"` //nolint:tagliatelle // ffprobe JSON
	Tags       map[string]string `json:"tags"`
}

type ffprobeStream struct {
	CodecType  string            `json:"codec_type"` //nolint:tagliatelle // ffprobe JSON
	CodecName  string            `json:"codec_name"` //nolint:tagliatelle // ffprobe JSON
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	RFrameRate string            `json:"r_frame_rate"` //nolint:tagliatelle // ffprobe JSON
	Channels   int               `json:"channels"`
	Tags       map[string]string `json:"tags"`
}

// ProbePath runs ffprobe on absPath and returns normalized metadata.
func ProbePath(absPath string) (VideoFields, error) {
	return ProbePathContext(context.Background(), absPath)
}

// ProbePathContext runs ffprobe with cancellation support.
func ProbePathContext(ctx context.Context, absPath string) (VideoFields, error) {
	output, err := exec.CommandContext(
		ctx,
		"ffprobe",
		"-v", "quiet",
		"-print_format", "json",
		"-show_format",
		"-show_streams",
		absPath,
	).Output()
	if err != nil {
		return VideoFields{}, fmt.Errorf("ffprobe %s: %w", filepath.Base(absPath), err)
	}

	var parsed ffprobeOutput
	err = json.Unmarshal(output, &parsed)
	if err != nil {
		return VideoFields{}, fmt.Errorf("parse ffprobe json: %w", err)
	}

	return mapFFProbe(parsed), nil
}

// ParseFFProbeJSON maps recorded ffprobe JSON into VideoFields (for tests).
func ParseFFProbeJSON(raw []byte) (VideoFields, error) {
	var parsed ffprobeOutput
	err := json.Unmarshal(raw, &parsed)
	if err != nil {
		return VideoFields{}, fmt.Errorf("parse ffprobe json: %w", err)
	}

	return mapFFProbe(parsed), nil
}

func mapFFProbe( //nolint:cyclop,gocognit // stream selection stays explicit
	parsed ffprobeOutput,
) VideoFields {
	scheme := SchemeFromFormat(parsed.Format.FormatName)
	fields := VideoFromCanonical(AdaptTags(scheme, parsed.Format.Tags))
	fields.ProbeScheme = scheme
	fields.ProbeRaw = cloneTagMap(parsed.Format.Tags)

	// Editorial tags come from the container/format only. Stream titles are
	// track labels (e.g. "DD 2.0 @ 192 kbps") and must not become the file title.

	if parsed.Format.Duration != "" {
		seconds, parseErr := strconv.ParseFloat(parsed.Format.Duration, 64)
		if parseErr == nil {
			fields.DurationSeconds = &seconds
		}
	}

	if parsed.Format.BitRate != "" {
		bitrate, parseErr := strconv.ParseInt(parsed.Format.BitRate, 10, 64)
		if parseErr == nil {
			fields.Bitrate = &bitrate
		}
	}

	var audioLanguages []string
	for _, stream := range parsed.Streams {
		switch stream.CodecType {
		case "video":
			if fields.VideoCodec == nil && stream.CodecName != "" {
				codec := stream.CodecName
				fields.VideoCodec = &codec
			}
			if fields.Width == nil && stream.Width > 0 {
				width := stream.Width
				fields.Width = &width
			}
			if fields.Height == nil && stream.Height > 0 {
				height := stream.Height
				fields.Height = &height
			}
			if fields.FrameRate == nil && stream.RFrameRate != "" && stream.RFrameRate != "0/0" {
				frameRate := stream.RFrameRate
				fields.FrameRate = &frameRate
			}
		case "audio":
			if fields.AudioCodec == nil && stream.CodecName != "" {
				codec := stream.CodecName
				fields.AudioCodec = &codec
			}
			if fields.AudioChannels == nil && stream.Channels > 0 {
				channels := stream.Channels
				fields.AudioChannels = &channels
			}
			if lang := firstNonEmpty(stream.Tags["language"], stream.Tags["LANGUAGE"]); lang != "" {
				audioLanguages = appendUnique(audioLanguages, lang)
			}
		}
	}

	if len(audioLanguages) > 0 {
		fields.AudioLanguages = audioLanguages
	}

	return fields
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

func parseIntTag(raw string) (int, bool) {
	if raw == "" || !isAllDigits(raw) {
		return 0, false
	}

	digits := strings.TrimLeft(raw, "0")
	if digits == "" {
		return 0, true
	}

	parsed, err := strconv.Atoi(digits)
	if err != nil {
		return 0, false
	}

	return parsed, true
}

func isAllDigits(raw string) bool {
	if raw == "" {
		return false
	}

	for _, r := range raw {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

// parseYearValue accepts a plain integer or an ISO date/timestamp whose year
// is the first four digits (2011, 2011-05-04, 2011-05-04T07:00:00Z).
func parseYearValue(raw string) (int, bool) {
	raw = strings.TrimSpace(raw)
	if year, ok := parseIntTag(raw); ok {
		return year, true
	}

	if len(raw) < yearPrefixLength || !isAllDigits(raw[:yearPrefixLength]) {
		return 0, false
	}

	if len(raw) > yearPrefixLength {
		switch raw[yearPrefixLength] {
		case '-', 'T', 't':
		default:
			return 0, false
		}
	}

	parsed, err := strconv.Atoi(raw[:yearPrefixLength])
	if err != nil {
		return 0, false
	}

	return parsed, true
}

func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	// A spaced slash is a list separator. "Face/Off" and "AC/DC" stay one value.
	raw = strings.ReplaceAll(raw, " / ", ",")
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '|'
	})

	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

func normalizeReleaseDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	if len(raw) >= yearPrefixLength && raw[0] >= '0' && raw[0] <= '9' {
		const isoDateLength = 10
		if len(raw) >= isoDateLength && raw[4] == '-' {
			return raw[:isoDateLength]
		}

		if len(raw) >= yearPrefixLength {
			return raw[:yearPrefixLength] + "-01-01"
		}
	}

	return raw
}

func cloneTagMap(tags map[string]string) map[string]string {
	if len(tags) == 0 {
		return map[string]string{}
	}

	cloned := make(map[string]string, len(tags))
	maps.Copy(cloned, tags)

	return cloned
}

func appendUnique(items []string, value string) []string {
	if slices.Contains(items, value) {
		return items
	}

	return append(items, value)
}

// IsVideoExtension reports whether ext is a supported video container.
func IsVideoExtension(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mkv", ".mp4", ".m4v", ".avi", ".ts", ".m2ts", ".webm", ".mov", ".wmv", ".mpg", ".mpeg":
		return true
	default:
		return false
	}
}
