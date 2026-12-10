package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sudoStream/internal/auth"
	"sudoStream/internal/playgrant"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestPlayGrant_PlaybackURLAndUnauthenticatedFetch(t *testing.T) {
	t.Parallel()

	allure.Test(t, "playback mints one grant and play/stream serve it without a JWT", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/grant.webm")
		fixture.writeReadyCache(t)
		err := os.WriteFile(
			filepath.Join(fixture.cacheDir(), "master.m3u8"),
			[]byte("#EXTM3U\n0/index.m3u8\n"),
			0o600,
		)
		if err != nil {
			t.Fatalf("rewrite master: %v", err)
		}
		store := playgrant.NewStore(time.Hour)
		handler := fixture.handler()
		handler.playGrants = store

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/playback/"+fixture.rel,
			nil,
		)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/" + fixture.rel}}
		ctx.Set(userContextKey, auth.PublicUser{ID: "user-1", Email: "a@b.c", Role: auth.RoleUser})
		handler.playback(ctx)

		if recorder.Code != http.StatusOK {
			t.Fatalf("playback status: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		var body PlaybackResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if !strings.HasPrefix(body.MasterURL, "/api/play/g/") || !strings.HasSuffix(body.MasterURL, "/master.m3u8") {
			t.Fatalf("masterUrl: got %q", body.MasterURL)
		}

		second := httptest.NewRecorder()
		ctx2, _ := gin.CreateTestContext(second)
		ctx2.Request = ctx.Request
		ctx2.Params = ctx.Params
		ctx2.Set(userContextKey, auth.PublicUser{ID: "user-1", Email: "a@b.c", Role: auth.RoleUser})
		handler.playback(ctx2)
		var again PlaybackResponse
		if err := json.Unmarshal(second.Body.Bytes(), &again); err != nil {
			t.Fatalf("decode second: %v", err)
		}
		if again.MasterURL != body.MasterURL {
			t.Fatalf("grant rotated: %q then %q", body.MasterURL, again.MasterURL)
		}

		playPath := strings.TrimPrefix(body.MasterURL, "/api/play")
		playRec := httptest.NewRecorder()
		playCtx, _ := gin.CreateTestContext(playRec)
		playCtx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			body.MasterURL+"?access_token=should-not-leak",
			nil,
		)
		playCtx.Params = gin.Params{{Key: playTestPathParamKey, Value: playPath}}
		handler.play(playCtx)
		if playRec.Code != http.StatusOK {
			t.Fatalf("play status: got %d body=%s", playRec.Code, playRec.Body.String())
		}
		if !strings.Contains(playRec.Body.String(), "0/index.m3u8") ||
			strings.Contains(playRec.Body.String(), "access_token") {
			t.Fatalf("playlist: %s", playRec.Body.String())
		}

		grant, _ := store.Mint("user-1", fixture.rel, playgrant.ModeDirect, time.Now())
		streamRec := httptest.NewRecorder()
		streamCtx, _ := gin.CreateTestContext(streamRec)
		streamCtx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/stream/g/"+grant.ID,
			nil,
		)
		streamCtx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/g/" + grant.ID}}
		handler.stream(streamCtx)
		if streamRec.Code != http.StatusOK {
			t.Fatalf("stream status: got %d body=%s", streamRec.Code, streamRec.Body.String())
		}
		if streamRec.Body.String() != "fake-video" {
			t.Fatalf("stream body: got %q", streamRec.Body.String())
		}
	})
}

func TestPlayGrant_ExpiredAndUnknownMiss(t *testing.T) {
	t.Parallel()

	allure.Test(t, "expired and unknown play grants return 404", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		fixture := newPlayTestFixture(t, "movies/expired.webm")
		store := playgrant.NewStore(time.Hour)
		expired, _ := store.Mint("user-1", fixture.rel, playgrant.ModeHLS, time.Now().Add(-2*time.Hour))
		handler := fixture.handler()
		handler.playGrants = store

		recorder := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(recorder)
		ctx.Request = httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/play/g/"+expired.ID+"/master.m3u8", nil)
		ctx.Params = gin.Params{{Key: playTestPathParamKey, Value: "/g/" + expired.ID + "/master.m3u8"}}
		handler.play(ctx)
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("expired: got %d body=%s", recorder.Code, recorder.Body.String())
		}

		unknown := httptest.NewRecorder()
		unknownCtx, _ := gin.CreateTestContext(unknown)
		unknownCtx.Request = httptest.NewRequestWithContext(
			context.Background(),
			http.MethodGet,
			"/api/play/g/6ba7b810-9dad-11d1-80b4-00c04fd430c8/master.m3u8",
			nil,
		)
		unknownCtx.Params = gin.Params{{
			Key:   playTestPathParamKey,
			Value: "/g/6ba7b810-9dad-11d1-80b4-00c04fd430c8/master.m3u8",
		}}
		handler.play(unknownCtx)
		if unknown.Code != http.StatusNotFound {
			t.Fatalf("unknown: got %d", unknown.Code)
		}
	})
}

func TestPlayPath_RequiresSession(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "path play and stream require a session; an unknown grant does not", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)
		router := newAuthTestRouter(t)

		play := httptest.NewRecorder()
		router.ServeHTTP(play, httptest.NewRequest(http.MethodGet, "/api/play/movies/a.mkv/master.m3u8", nil))
		if play.Code != http.StatusUnauthorized {
			t.Fatalf("play: got %d want 401", play.Code)
		}

		stream := httptest.NewRecorder()
		router.ServeHTTP(stream, httptest.NewRequest(http.MethodGet, "/api/stream/movies/a.mkv", nil))
		if stream.Code != http.StatusUnauthorized {
			t.Fatalf("stream: got %d want 401", stream.Code)
		}

		grant := httptest.NewRecorder()
		router.ServeHTTP(grant, httptest.NewRequest(
			http.MethodGet,
			"/api/play/g/6ba7b810-9dad-11d1-80b4-00c04fd430c8/master.m3u8",
			nil,
		))
		if grant.Code != http.StatusNotFound {
			t.Fatalf("unknown grant: got %d want 404 body=%s", grant.Code, grant.Body.String())
		}
	})
}
