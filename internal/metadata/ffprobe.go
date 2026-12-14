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
	Format   ffprobeFormat    `json:"format"`
	Streams  []ffprobeStream  `json:"streams"`
	Chapters []ffprobeChapter `json:"chapters"`
}

type ffprobeFormat struct {
	FormatName string            `json:"format_name"` //nolint:tagliatelle // ffprobe JSON
	Duration   string            `json:"duration"`
	StartTime  string            `json:"start_time"` //nolint:tagliatelle // ffprobe JSON
	BitRate    string            `json:"bit_rate"`   //nolint:tagliatelle // ffprobe JSON
	Tags       map[string]string `json:"tags"`
}

type ffprobeSideData struct {
	SideDataType string `json:"side_data_type"` //nolint:tagliatelle // ffprobe JSON
}

type ffprobeChapter struct {
	StartTime string            `json:"start_time"` //nolint:tagliatelle // ffprobe JSON
	EndTime   string            `json:"end_time"`   //nolint:tagliatelle // ffprobe JSON
	Tags      map[string]string `json:"tags"`
}

type ffprobeStream struct {
	Index            int               `json:"index"`
	CodecType        string            `json:"codec_type"` //nolint:tagliatelle // ffprobe JSON
	CodecName        string            `json:"codec_name"` //nolint:tagliatelle // ffprobe JSON
	Profile          string            `json:"profile"`
	Width            int               `json:"width"`
	Height           int               `json:"height"`
	PixFmt           string            `json:"pix_fmt"`             //nolint:tagliatelle // ffprobe JSON
	BitsPerRawSample string            `json:"bits_per_raw_sample"` //nolint:tagliatelle // ffprobe JSON
	RFrameRate       string            `json:"r_frame_rate"`        //nolint:tagliatelle // ffprobe JSON
	AvgFrameRate     string            `json:"avg_frame_rate"`      //nolint:tagliatelle // ffprobe JSON
	Channels         int               `json:"channels"`
	ChannelLayout    string            `json:"channel_layout"`  //nolint:tagliatelle // ffprobe JSON
	ColorTransfer    string            `json:"color_transfer"`  //nolint:tagliatelle // ffprobe JSON
	ColorPrimaries   string            `json:"color_primaries"` //nolint:tagliatelle // ffprobe JSON
	ColorSpace       string            `json:"color_space"`     //nolint:tagliatelle // ffprobe JSON
	Disposition      map[string]int    `json:"disposition"`
	Tags             map[string]string `json:"tags"`
	SideData         []ffprobeSideData `json:"side_data_list"` //nolint:tagliatelle // ffprobe JSON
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
		"-show_chapters",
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

	return applyNativeMKV(absPath, applyNativeMP4(absPath, mapFFProbe(parsed))), nil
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

func mapFFProbe(parsed ffprobeOutput) VideoFields {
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

	start, parseErr := strconv.ParseFloat(parsed.Format.StartTime, 64)
	if parseErr == nil {
		fields.ContainerStart = &start
	}

	applyProbedStreams(&fields, parsed.Streams)
	fields.Chapters = probedChapters(parsed.Chapters)

	return fields
}

func applyProbedStreams(fields *VideoFields, streams []ffprobeStream) {
	if len(streams) == 0 {
		return
	}

	var audioLanguages []string
	videoCount := 0
	mapped := make([]MediaStream, 0, len(streams))
	for _, stream := range streams {
		item, keep := takeProbedStream(stream)
		if !keep {
			continue
		}

		mapped = append(mapped, item)
		videoCount = noteProbedStream(fields, stream, item, videoCount, &audioLanguages)
	}

	if videoCount > 0 {
		fields.VideoStreamCount = &videoCount
	}
	if len(audioLanguages) > 0 {
		fields.AudioLanguages = audioLanguages
	}
	if len(mapped) > 0 {
		fields.Streams = mapped
	}
}

func takeProbedStream(stream ffprobeStream) (MediaStream, bool) {
	if stream.CodecType == streamVideo && stream.Disposition["attached_pic"] == 1 {
		return MediaStream{}, false
	}

	return mediaStreamFromProbe(stream), true
}

func noteProbedStream(
	fields *VideoFields,
	stream ffprobeStream,
	item MediaStream,
	videoCount int,
	audioLanguages *[]string,
) int {
	switch stream.CodecType {
	case streamVideo:
		videoCount++
		applyFirstVideo(fields, stream, videoCount)
	case streamAudio:
		applyFirstAudio(fields, stream)
		if item.Language != "" {
			*audioLanguages = appendUnique(*audioLanguages, item.Language)
		}
	}

	return videoCount
}

func applyFirstVideo(fields *VideoFields, stream ffprobeStream, count int) {
	if count != 1 {
		return
	}

	assignProbeString(&fields.VideoCodec, stream.CodecName)
	assignProbeInt(&fields.Width, stream.Width)
	assignProbeInt(&fields.Height, stream.Height)
	frameRate := firstNonEmpty(stream.AvgFrameRate, stream.RFrameRate)
	if frameRate == "0/0" {
		frameRate = ""
	}
	assignProbeString(&fields.FrameRate, frameRate)
	assignProbeString(&fields.PixFmt, stream.PixFmt)
	assignProbeString(&fields.ColorTransfer, stream.ColorTransfer)
	assignProbeString(&fields.ColorPrimaries, stream.ColorPrimaries)
	assignProbeString(&fields.ColorSpace, stream.ColorSpace)
}

func assignProbeString(dst **string, value string) {
	value = strings.TrimSpace(value)
	if *dst != nil || value == "" {
		return
	}

	*dst = &value
}

func assignProbeInt(dst **int, value int) {
	if *dst != nil || value <= 0 {
		return
	}

	*dst = &value
}

func applyFirstAudio(fields *VideoFields, stream ffprobeStream) {
	if fields.AudioCodec == nil && stream.CodecName != "" {
		codec := stream.CodecName
		fields.AudioCodec = &codec
	}
	if fields.AudioChannels == nil && stream.Channels > 0 {
		channels := stream.Channels
		fields.AudioChannels = &channels
	}
}

func mediaStreamFromProbe(stream ffprobeStream) MediaStream {
	side := make([]string, 0, len(stream.SideData))
	for _, item := range stream.SideData {
		side = append(side, item.SideDataType)
	}

	item := MediaStream{
		Index:          stream.Index,
		Type:           stream.CodecType,
		Codec:          stream.CodecName,
		Profile:        strings.TrimSpace(stream.Profile),
		PixFmt:         strings.TrimSpace(stream.PixFmt),
		BitDepth:       bitDepthFromProbe(stream.BitsPerRawSample, stream.PixFmt),
		FPS:            firstNonEmpty(stream.AvgFrameRate, stream.RFrameRate),
		HDR:            hdrLabel(stream.CodecName, stream.ColorTransfer, side),
		Layout:         strings.TrimSpace(stream.ChannelLayout),
		Language:       firstNonEmpty(stream.Tags["language"], stream.Tags["LANGUAGE"]),
		Title:          firstNonEmpty(stream.Tags["title"], stream.Tags["TITLE"], mp4TrackName(stream.Tags["handler_name"])),
		ColorTransfer:  strings.TrimSpace(stream.ColorTransfer),
		ColorPrimaries: strings.TrimSpace(stream.ColorPrimaries),
		ColorSpace:     strings.TrimSpace(stream.ColorSpace),
	}
	if stream.Width > 0 {
		width := stream.Width
		item.Width = &width
	}
	if stream.Height > 0 {
		height := stream.Height
		item.Height = &height
	}
	if stream.Channels > 0 {
		channels := stream.Channels
		item.Channels = &channels
	}
	if stream.Disposition != nil {
		item.Default = stream.Disposition["default"] == 1
		item.Forced = stream.Disposition["forced"] == 1
		item.HearingImpaired = stream.Disposition["hearing_impaired"] == 1
		item.Commentary = stream.Disposition["comment"] == 1 || stream.Disposition["description"] == 1
	}

	return item
}

func probedChapters(raw []ffprobeChapter) []MediaChapter {
	if len(raw) == 0 {
		return nil
	}

	chapters := make([]MediaChapter, 0, len(raw))
	for _, chapter := range raw {
		start, _ := strconv.ParseFloat(chapter.StartTime, 64)
		end, _ := strconv.ParseFloat(chapter.EndTime, 64)
		title := ""
		if chapter.Tags != nil {
			title = strings.TrimSpace(firstNonEmpty(chapter.Tags["title"], chapter.Tags["TITLE"]))
		}
		chapters = append(chapters, MediaChapter{Start: start, End: end, Title: title})
	}

	return chapters
}

// mp4TrackName is the MP4 handler name when it is a real track label.
// Muxer defaults ("SoundHandler", "Core Media Audio", …) are not titles.
func mp4TrackName(handler string) string {
	name := strings.TrimSpace(handler)
	lower := strings.ToLower(name)
	if strings.Contains(lower, "handler") || strings.HasPrefix(lower, "core media") ||
		strings.HasPrefix(lower, "iso media") {
		return ""
	}

	return name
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
