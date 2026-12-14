package transcode

import (
	"fmt"
	"sudoStream/internal/metadata"
)

// StoredSource restores playback information from an indexed stream inventory.
func StoredSource(fields metadata.VideoFields) (SourceInfo, bool) {
	if !storedProbeComplete(fields) {
		return SourceInfo{}, false
	}

	source := sourceInfoFromProbeOutput(probeOutput{Streams: probeStreams(fields.Streams)})
	if !storedSourceUsable(source, *fields.VideoStreamCount) {
		return SourceInfo{}, false
	}

	applyStoredTiming(&source, fields)

	return source, true
}

func storedProbeComplete(fields metadata.VideoFields) bool {
	return fields.DurationSeconds != nil &&
		*fields.DurationSeconds > 0 &&
		fields.VideoStreamCount != nil
}

func storedSourceUsable(source SourceInfo, videoCount int) bool {
	return source.Height > 0 && source.VideoCodec != "" && source.VideoStreamCount == videoCount
}

func probeStreams(tracks []metadata.MediaStream) []probeStream {
	streams := make([]probeStream, 0, len(tracks))
	for _, track := range tracks {
		streams = append(streams, probeStreamFromTrack(track))
	}

	return streams
}

func probeStreamFromTrack(track metadata.MediaStream) probeStream {
	stream := probeStream{
		Index:          track.Index,
		CodecType:      track.Type,
		CodecName:      track.Codec,
		AvgFrameRate:   track.FPS,
		ChannelLayout:  track.Layout,
		PixFmt:         track.PixFmt,
		ColorSpace:     track.ColorSpace,
		ColorPrimaries: track.ColorPrimaries,
		ColorTransfer:  track.ColorTransfer,
		Tags: map[string]string{
			"language": track.Language,
			"title":    track.Title,
		},
		Disposition: map[string]int{},
	}
	if track.Width != nil {
		stream.Width = *track.Width
	}
	if track.Height != nil {
		stream.Height = *track.Height
	}
	if track.Channels != nil {
		stream.Channels = *track.Channels
	}
	if track.Default {
		stream.Disposition["default"] = 1
	}
	if track.Commentary {
		stream.Disposition["comment"] = 1
	}

	return stream
}

func applyStoredTiming(source *SourceInfo, fields metadata.VideoFields) {
	source.DurationSeconds = *fields.DurationSeconds
	if fields.ContainerStart != nil {
		source.StartSeconds = *fields.ContainerStart
	}
	if fields.Bitrate != nil {
		source.Bitrate = *fields.Bitrate
	}

	source.Chapters = make([]ChapterInfo, 0, len(fields.Chapters))
	for index, chapter := range fields.Chapters {
		title := chapter.Title
		if title == "" {
			title = fmt.Sprintf("Chapter %d", index+1)
		}
		source.Chapters = append(source.Chapters, ChapterInfo{
			StartSeconds: chapter.Start,
			EndSeconds:   chapter.End,
			Title:        title,
		})
	}
}
