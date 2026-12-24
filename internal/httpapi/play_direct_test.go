package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sudoStream/internal/playback"
	"sudoStream/internal/transcode"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestStreamHandler_ServesInlineRange(t *testing.T) {
	t.Parallel()

	allure.Test(t, "GET /api/stream serves video inline with Accept-Ranges", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/direct.mp4")
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/stream/"+fixture.rel,
			nil,
		)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/" + fixture.rel}}

		fixture.handler().stream(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(recorder.Header().Get("Content-Disposition"), "inline") {
			t.Fatalf("expected inline disposition, got %q", recorder.Header().Get("Content-Disposition"))
		}
		if recorder.Body.String() != "fake-video" {
			t.Fatalf("body: got %q", recorder.Body.String())
		}
	})
}

func TestStreamHandler_ServesAudioInline(t *testing.T) {
	t.Parallel()

	allure.Test(t, "GET /api/stream serves audio inline with audio Content-Type", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "music/track.mp3")
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/stream/"+fixture.rel,
			nil,
		)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/" + fixture.rel}}

		fixture.handler().stream(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}
		if got := recorder.Header().Get("Content-Type"); !strings.HasPrefix(got, "audio/") {
			t.Fatalf("Content-Type: got %q", got)
		}
		if recorder.Body.String() != "fake-video" {
			t.Fatalf("body: got %q", recorder.Body.String())
		}
	})
}

func TestStreamHandler_RejectsNonMedia(t *testing.T) {
	t.Parallel()

	allure.Test(t, "GET /api/stream rejects a text file", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "docs/notes.txt")
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/stream/"+fixture.rel,
			nil,
		)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/" + fixture.rel}}

		fixture.handler().stream(ctx)

		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}
	})
}

func TestPlayback_AudioDirectPlayWithoutTranscode(t *testing.T) {
	t.Parallel()

	allure.Test(t, "POST /api/playback returns audio directPlay without a transcode service", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "music/track.mp3")
		handler := &handler{media: fixture.media}
		body, err := json.Marshal(PlaybackNegotiateRequest{Transcode: true})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/playback/"+fixture.rel,
			bytes.NewReader(body),
		)
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/" + fixture.rel}}

		handler.playbackNegotiate(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		var payload PlaybackResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if payload.PlayMethod != playback.MethodDirectPlay {
			t.Fatalf("playMethod: got %q", payload.PlayMethod)
		}
		if payload.StreamURL == "" {
			t.Fatal("expected streamUrl")
		}
		if payload.MasterURL != "" {
			t.Fatalf("masterUrl should be empty, got %q", payload.MasterURL)
		}
		if payload.Status != transcode.StatusReady {
			t.Fatalf("status: got %q", payload.Status)
		}
	})
}

func TestPlayback_AudioMissingFile(t *testing.T) {
	t.Parallel()

	allure.Test(t, "POST /api/playback returns 404 for a missing audio file", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "music/track.mp3")
		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/playback/music/missing.mp3",
			nil,
		)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/music/missing.mp3"}}

		fixture.handler().playbackNegotiate(ctx)

		if recorder.Code != http.StatusNotFound {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}
	})
}

func TestStreamContentType_AudioAndVideoFallbacks(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		ext  string
		want string
	}{
		{name: "mp3", ext: ".mp3", want: "audio/mpeg"},
		{name: "aac", ext: ".aac", want: "audio/aac"},
		{name: "mp4", ext: ".mp4", want: "video/mp4"},
	} {
		allure.Test(t, "stream content type — "+tc.name, func(a *allure.Context) {
			t := a.T()
			got := streamContentType("unused", tc.ext)
			if got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestPlaybackNegotiate_DirectPlayWhenProfileMatches(t *testing.T) {
	t.Parallel()

	allure.Test(t, "POST /api/playback returns directPlay + streamUrl", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/direct.mp4")
		meta := fixture.sourceMeta()
		meta.VideoCodec = playTestCodecH264
		meta.PackagingMode = transcode.PackagingRemux
		fixture.writePublishedCacheWithMeta(t, meta)

		body, err := json.Marshal(PlaybackNegotiateRequest{
			DeviceProfile: &playback.DeviceProfile{
				MaxStaticBitrate: 120_000_000,
				DirectPlay: []playback.DirectPlayProfile{{
					Container:  "mp4",
					VideoCodec: playTestCodecH264,
					AudioCodec: "aac",
				}},
			},
			Transcode: true,
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/playback/"+fixture.rel,
			bytes.NewReader(body),
		)
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: fixture.rel}}

		fixture.handler().playbackNegotiate(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		var resp PlaybackResponse
		err = json.Unmarshal(recorder.Body.Bytes(), &resp)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.PlayMethod != playback.MethodDirectPlay {
			t.Fatalf("playMethod: got %q want directPlay", resp.PlayMethod)
		}
		if resp.Status != transcode.StatusReady {
			t.Fatalf("status: got %q want ready", resp.Status)
		}
		if !strings.HasPrefix(resp.StreamURL, "/api/stream/") {
			t.Fatalf("streamUrl: got %q", resp.StreamURL)
		}
		if resp.MasterURL != "" {
			t.Fatalf("expected empty masterUrl for Direct Play, got %q", resp.MasterURL)
		}
		if len(resp.Chapters) != 2 {
			t.Fatalf("expected chapters from cached source meta, got %+v", resp.Chapters)
		}
	})
}

func TestSourceCapsForPlayback_UsesCachedMetaWithoutProbe(t *testing.T) {
	t.Parallel()

	allure.Test(t, "sourceCapsForPlayback returns caps and chapters from source meta", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/caps.mp4")
		meta := fixture.sourceMeta()
		meta.VideoCodec = playTestCodecH264
		meta.PackagingMode = transcode.PackagingRemux
		fixture.writePublishedCacheWithMeta(t, meta)

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/playback/"+fixture.rel,
			nil,
		)

		caps, chapters, err := fixture.handler().sourceCapsForPlayback(
			ctx,
			fixture.abs,
			fixture.rel,
			fixture.cacheDir(),
		)
		if err != nil {
			t.Fatalf("sourceCapsForPlayback: %v", err)
		}
		if caps.VideoCodec != playTestCodecH264 {
			t.Fatalf("video codec: got %q", caps.VideoCodec)
		}
		if !caps.RemuxOK {
			t.Fatal("expected RemuxOK from PackagingRemux meta")
		}
		if len(chapters) != 2 {
			t.Fatalf("chapters: got %d want 2", len(chapters))
		}
	})
}

func TestPlaybackNegotiate_RemuxWhenProfileMisses(t *testing.T) {
	t.Parallel()

	allure.Test(t, "POST /api/playback falls back to remux HLS when Direct Play impossible", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/remux.mkv")
		meta := fixture.sourceMeta()
		meta.VideoCodec = playTestCodecH264
		meta.PackagingMode = transcode.PackagingRemux
		fixture.writePublishedCacheWithMeta(t, meta)

		body, err := json.Marshal(PlaybackNegotiateRequest{
			DeviceProfile: &playback.DeviceProfile{
				DirectPlay: []playback.DirectPlayProfile{{
					Container:  "webm",
					VideoCodec: "vp9",
					AudioCodec: "opus",
				}},
			},
			Transcode: true,
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/playback/"+fixture.rel,
			bytes.NewReader(body),
		)
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: fixture.rel}}

		fixture.handler().playbackNegotiate(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		var resp PlaybackResponse
		err = json.Unmarshal(recorder.Body.Bytes(), &resp)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.PlayMethod != playback.MethodRemux {
			t.Fatalf("playMethod: got %q want remux", resp.PlayMethod)
		}
		if resp.StreamURL != "" {
			t.Fatalf("expected no streamUrl, got %q", resp.StreamURL)
		}
		if resp.MasterURL == "" {
			t.Fatal("expected masterUrl for HLS remux")
		}
	})
}

func TestPlaybackNegotiate_TranscodeWhenLowerQuality(t *testing.T) {
	t.Parallel()

	allure.Test(t, "POST /api/playback uses transcode when lower quality selected", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/ladder.mp4")
		meta := fixture.sourceMeta()
		meta.Height = 1080
		meta.VideoCodec = playTestCodecH264
		meta.PackagingMode = transcode.PackagingRemux
		fixture.writePublishedCacheWithMeta(t, meta)

		body, err := json.Marshal(PlaybackNegotiateRequest{
			DeviceProfile: &playback.DeviceProfile{
				DirectPlay: []playback.DirectPlayProfile{{
					Container:  "mp4",
					VideoCodec: playTestCodecH264,
					AudioCodec: "aac",
				}},
			},
			QualityHeight: 720,
			Transcode:     true,
		})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/playback/"+fixture.rel,
			bytes.NewReader(body),
		)
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: fixture.rel}}

		fixture.handler().playbackNegotiate(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		var resp PlaybackResponse
		err = json.Unmarshal(recorder.Body.Bytes(), &resp)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if resp.PlayMethod != playback.MethodTranscode {
			t.Fatalf("playMethod: got %q want transcode", resp.PlayMethod)
		}
	})
}
