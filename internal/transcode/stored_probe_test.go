package transcode

import (
	"sudoStream/internal/metadata"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestStoredSource(t *testing.T) {
	t.Parallel()
	allure.Test(t, "Stored streams restore playback tracks and reject incomplete probes", func(a *allure.Context) {
		height, count, duration := 1080, 1, 50.5
		fields := metadata.VideoFields{Height: &height, VideoStreamCount: &count, DurationSeconds: &duration}
		if _, ok := StoredSource(fields); ok {
			a.T().Fatal("accepted legacy summary without streams")
		}
		fields.Streams = []metadata.MediaStream{{Type: "video", Codec: "hevc", Height: &height, ColorTransfer: "smpte2084"}, {Type: "audio", Index: 2, Codec: "aac"}, {Type: "audio", Index: 3, Codec: "ac3", Default: true}, {Type: "subtitle", Index: 4, Language: "eng"}}
		source, ok := StoredSource(fields)
		if !ok || !source.NeedsToneMap() || source.AudioCodec != "ac3" || source.AudioStreams[0].Index != 3 || source.SubtitleStreams[0].Index != 4 || source.Chapters == nil {
			a.T().Fatalf("unexpected stored source: %+v", source)
		}
	})
}
