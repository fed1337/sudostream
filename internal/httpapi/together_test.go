package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sudoStream/internal/auth"
	"sudoStream/internal/playgrant"
	"sudoStream/internal/together"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestWatchTogether_PublicRoom(t *testing.T) {
	t.Parallel()

	allure.Test(t, "a guest joins a watch room and the latest playhead wins", func(a *allure.Context) {
		t := a.T()
		handler, hostRouter := newWatchTestRouter(t, "movies/room.webm", time.Hour, 2*time.Hour)
		openRouter := newWatchEngine(handler, nil)
		guest := auth.PublicUser{ID: "guest-user", Role: auth.RoleUser}
		guestRouter := newWatchEngine(handler, &guest)

		denied := watchJSON(t, openRouter, http.MethodPost, "/api/watch-together", "")
		if denied.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous create: %d %s", denied.Code, denied.Body.String())
		}

		created := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together",
			`{"path":"movies/room.webm","playMethod":"directPlay"}`)
		if created.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", created.Code, created.Body.String())
		}

		room := decodeWatchRoom(t, created.Body)
		if room.MemberID == "" || room.MemberCount != 1 || room.StreamURL == "" || room.MasterURL == "" {
			t.Fatalf("room: %+v", room)
		}

		if !strings.HasPrefix(room.StreamURL, "/api/stream/g/") || !strings.Contains(room.MasterURL, "/master.m3u8") {
			t.Fatalf("urls: stream=%s master=%s", room.StreamURL, room.MasterURL)
		}

		stream := watchJSON(t, hostRouter, http.MethodGet, room.StreamURL, "")
		if stream.Code != http.StatusOK || !strings.Contains(stream.Body.String(), "fake-video") {
			t.Fatalf("stream: %d %s", stream.Code, stream.Body.String())
		}

		joined := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together/"+room.ID+"/join", `{}`)
		if joined.Code != http.StatusOK {
			t.Fatalf("join: %d %s", joined.Code, joined.Body.String())
		}

		guestRoom := decodeWatchRoom(t, joined.Body)
		if guestRoom.MemberCount != 2 || guestRoom.MemberID == "" || guestRoom.MemberID == room.MemberID {
			t.Fatalf("guest: %+v", guestRoom)
		}

		refreshed := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together/"+room.ID+"/join",
			`{"memberId":"`+guestRoom.MemberID+`"}`)
		if refreshed.Code != http.StatusOK {
			t.Fatalf("rejoin: %d %s", refreshed.Code, refreshed.Body.String())
		}

		if decodeWatchRoom(t, refreshed.Body).MemberCount != 2 {
			t.Fatal("refresh counted the guest twice")
		}

		first := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together/"+room.ID+"/playhead",
			`{"memberId":"`+room.MemberID+`","playing":true,"positionSeconds":4}`)
		second := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together/"+room.ID+"/playhead",
			`{"memberId":"`+guestRoom.MemberID+`","playing":false,"positionSeconds":40}`)
		head := decodePlayhead(t, second.Body)
		if second.Code != http.StatusOK || head.Playing || head.PositionSeconds != 40 || head.Seq != 2 {
			t.Fatalf("playhead: first=%d second=%d %+v", first.Code, second.Code, head)
		}

		outsider := watchJSON(t, hostRouter, http.MethodPost, "/api/watch-together/"+room.ID+"/playhead",
			`{"memberId":"`+room.ID+`","playing":true,"positionSeconds":1}`)
		if outsider.Code != http.StatusForbidden {
			t.Fatalf("outsider playhead: %d %s", outsider.Code, outsider.Body.String())
		}

		missing := watchJSON(t, hostRouter, http.MethodGet, "/api/watch-together/"+guestRoom.MemberID, "")
		if missing.Code != http.StatusNotFound {
			t.Fatalf("unknown room: %d", missing.Code)
		}

		forbidden := watchJSON(t, guestRouter, http.MethodDelete, "/api/watch-together/"+room.ID, "")
		if forbidden.Code != http.StatusForbidden {
			t.Fatalf("guest end: %d %s", forbidden.Code, forbidden.Body.String())
		}

		ended := watchJSON(t, hostRouter, http.MethodDelete, "/api/watch-together/"+room.ID, "")
		if ended.Code != http.StatusNoContent {
			t.Fatalf("end: %d %s", ended.Code, ended.Body.String())
		}

		gone := watchJSON(t, hostRouter, http.MethodGet, "/api/watch-together/"+room.ID, "")
		if gone.Code != http.StatusNotFound {
			t.Fatalf("after end: %d", gone.Code)
		}
	})
}

func TestWatchWantsHLS(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		query      string
		playMethod string
		want       bool
	}{
		{name: "hls room", playMethod: "hls", want: true},
		{name: "direct room", playMethod: "directPlay", want: false},
		{name: "direct query overrides an hls room", query: "direct", playMethod: "hls", want: false},
		{name: "hls query overrides a direct room", query: "hls", playMethod: "directPlay", want: true},
	} {
		allure.Test(t, "watch together delivery — "+tc.name, func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequest(http.MethodGet, "/api/watch-together/x?delivery="+tc.query, nil)
			room := together.Room{PlayMethod: tc.playMethod}
			got := watchWantsHLS(ctx, room)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestWatchTogether_Leave(t *testing.T) {
	t.Parallel()

	allure.Test(t, "a guest can leave and the host leaving keeps the same file", func(a *allure.Context) {
		t := a.T()
		_, router := newWatchTestRouter(t, "movies/room.webm", time.Hour, time.Hour)
		created := watchJSON(t, router, http.MethodPost, "/api/watch-together",
			`{"path":"movies/room.webm","playMethod":"directPlay"}`)
		room := decodeWatchRoom(t, created.Body)
		joined := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/join", `{}`)
		guest := decodeWatchRoom(t, joined.Body)

		left := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/leave",
			`{"memberId":"`+guest.MemberID+`"}`)
		if left.Code != http.StatusNoContent {
			t.Fatalf("guest leave: %d %s", left.Code, left.Body.String())
		}

		again := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/leave",
			`{"memberId":"`+guest.MemberID+`"}`)
		if again.Code != http.StatusNoContent {
			t.Fatalf("repeat leave: %d %s", again.Code, again.Body.String())
		}

		current := watchJSON(t, router, http.MethodGet, "/api/watch-together/"+room.ID, "")
		if current.Code != http.StatusOK || decodeWatchRoom(t, current.Body).MemberCount != 1 {
			t.Fatalf("after guest leave: %d %s", current.Code, current.Body.String())
		}

		empty := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/leave", "")
		if empty.Code != http.StatusBadRequest {
			t.Fatalf("empty leave: %d", empty.Code)
		}

		stayed := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/leave",
			`{"memberId":"`+room.MemberID+`"}`)
		if stayed.Code != http.StatusNoContent {
			t.Fatalf("host leave: %d %s", stayed.Code, stayed.Body.String())
		}

		still := watchJSON(t, router, http.MethodGet, "/api/watch-together/"+room.ID, "")
		kept := decodeWatchRoom(t, still.Body)
		if still.Code != http.StatusOK || kept.MediaPath != room.MediaPath || kept.MemberCount != 1 {
			t.Fatalf("after host leave: %d %+v", still.Code, kept)
		}
	})
}

func TestWatchTogether_GrantStaysInsideRoom(t *testing.T) {
	t.Parallel()

	allure.Test(t, "a room play grant expires with the room and is not the host's normal grant", func(a *allure.Context) {
		t := a.T()
		handler, router := newWatchTestRouter(t, "movies/room.webm", 30*time.Minute, 2*time.Hour)
		created := watchJSON(t, router, http.MethodPost, "/api/watch-together",
			`{"path":"movies/room.webm","playMethod":"directPlay"}`)
		if created.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", created.Code, created.Body.String())
		}

		room := decodeWatchRoom(t, created.Body)
		grantID := strings.TrimPrefix(room.StreamURL, "/api/stream/g/")
		grant, ok := handler.playGrants.Lookup(grantID, time.Now())
		if !ok {
			t.Fatal("missing room grant")
		}

		if grant.ExpiresAt.Sub(room.ExpiresAt).Abs() > time.Second {
			t.Fatalf("grant expires %s room expires %s", grant.ExpiresAt, room.ExpiresAt)
		}

		minted, createdGrant := handler.playGrants.Mint(room.HostUserID, room.MediaPath, playgrant.ModeDirect, time.Now())
		if !createdGrant || minted.ID == grant.ID {
			t.Fatalf("mint reused the room grant: %+v", minted)
		}
	})
}

func TestWatchTogether_MissingFileEndsRoom(t *testing.T) {
	t.Parallel()

	allure.Test(t, "a missing file ends the watch room", func(a *allure.Context) {
		t := a.T()
		fixture := newPlayTestFixture(t, "movies/room.webm")
		handler := fixture.handler()
		handler.playGrants = playgrant.NewStore(time.Hour)
		handler.together = together.NewStore(time.Hour)
		router := newWatchEngine(handler, hostUser())
		created := watchJSON(t, router, http.MethodPost, "/api/watch-together",
			`{"path":"movies/room.webm","playMethod":"directPlay"}`)
		if created.Code != http.StatusCreated {
			t.Fatalf("create: %d %s", created.Code, created.Body.String())
		}

		room := decodeWatchRoom(t, created.Body)
		err := os.Remove(fixture.abs)
		if err != nil {
			t.Fatalf("remove: %v", err)
		}

		gone := watchJSON(t, router, http.MethodGet, "/api/watch-together/"+room.ID, "")
		if gone.Code != http.StatusNotFound {
			t.Fatalf("missing file: %d %s", gone.Code, gone.Body.String())
		}

		if _, found := handler.together.Get(room.ID, time.Now()); found {
			t.Fatal("expected the room to be closed")
		}
	})
}

func TestWatchTogether_SSE(t *testing.T) {
	t.Parallel()

	allure.Test(t, "watch together SSE delivers the latest playhead", func(a *allure.Context) {
		t := a.T()
		_, router := newWatchTestRouter(t, "movies/room.webm", time.Hour, time.Hour)
		server := httptest.NewServer(router)
		t.Cleanup(server.Close)

		created := watchJSON(t, router, http.MethodPost, "/api/watch-together",
			`{"path":"movies/room.webm","playMethod":"directPlay"}`)
		room := decodeWatchRoom(t, created.Body)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/watch-together/"+room.ID+"/events", nil)
		if err != nil {
			t.Fatalf("request: %v", err)
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("events: %v", err)
		}
		defer resp.Body.Close()

		reader := bufio.NewReader(resp.Body)
		name, data := readSSE(t, reader)
		if name != "playhead" || !strings.Contains(data, `"positionSeconds":0`) {
			t.Fatalf("first event: %s %s", name, data)
		}

		updated := watchJSON(t, router, http.MethodPost, "/api/watch-together/"+room.ID+"/playhead",
			`{"memberId":"`+room.MemberID+`","playing":true,"positionSeconds":42}`)
		if updated.Code != http.StatusOK {
			t.Fatalf("playhead: %d %s", updated.Code, updated.Body.String())
		}

		for {
			eventName, eventData := readSSE(t, reader)
			if eventName == "playhead" && strings.Contains(eventData, `"positionSeconds":42`) {
				if strings.Contains(eventData, "quality") || strings.Contains(eventData, "subtitle") {
					t.Fatalf("playhead carried client settings: %s", eventData)
				}

				return
			}
		}
	})
}

func newWatchTestRouter(
	t *testing.T,
	rel string,
	roomTTL, grantTTL time.Duration,
) (*handler, *gin.Engine) {
	t.Helper()

	fixture := newPlayTestFixture(t, rel)
	handler := fixture.handler()
	handler.playGrants = playgrant.NewStore(grantTTL)
	handler.together = together.NewStore(roomTTL)

	return handler, newWatchEngine(handler, hostUser())
}

func newWatchEngine(handler *handler, user *auth.PublicUser) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	api := router.Group("/api")
	asUser := func(c *gin.Context) {
		if user != nil {
			c.Set(userContextKey, *user)
		}
		c.Next()
	}
	api.POST("/watch-together", asUser, handler.createWatchTogether)
	api.DELETE("/watch-together/:id", asUser, handler.endWatchTogether)
	api.GET("/watch-together/:id", handler.getWatchTogether)
	api.POST("/watch-together/:id/join", handler.joinWatchTogether)
	api.POST("/watch-together/:id/leave", handler.leaveWatchTogether)
	api.POST("/watch-together/:id/playhead", handler.updateWatchPlayhead)
	api.GET("/watch-together/:id/events", handler.watchTogetherEvents)
	api.GET("/stream/*path", handler.stream)
	api.GET("/play/*path", handler.play)

	return router
}

func hostUser() *auth.PublicUser {
	return &auth.PublicUser{ID: "host-1", Role: auth.RoleUser}
}

func watchJSON(t *testing.T, router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}

	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	return recorder
}

func decodeWatchRoom(t *testing.T, body *bytes.Buffer) WatchTogetherRoom {
	t.Helper()

	var room WatchTogetherRoom
	err := json.Unmarshal(body.Bytes(), &room)
	if err != nil {
		t.Fatalf("room json: %v", err)
	}

	return room
}

func decodePlayhead(t *testing.T, body *bytes.Buffer) together.Playhead {
	t.Helper()

	var head together.Playhead
	err := json.Unmarshal(body.Bytes(), &head)
	if err != nil {
		t.Fatalf("playhead json: %v", err)
	}

	return head
}

func readSSE(t *testing.T, reader *bufio.Reader) (string, string) {
	t.Helper()

	var name, data string
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("sse: %v", err)
		}

		line = strings.TrimRight(line, "\r\n")
		if line == "" && (name != "" || data != "") {
			return name, data
		}

		if eventName, ok := strings.CutPrefix(line, "event: "); ok {
			name = eventName
		}

		if eventData, ok := strings.CutPrefix(line, "data: "); ok {
			data = eventData
		}
	}
}
