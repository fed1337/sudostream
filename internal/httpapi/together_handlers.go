package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"strings"
	"sudoStream/internal/auth"
	"sudoStream/internal/observability"
	"sudoStream/internal/playgrant"
	"sudoStream/internal/together"
	"sudoStream/internal/transcode"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const (
	watchPlayDirect = "directPlay"
	watchPlayHLS    = "hls"
	watchDelivery   = "delivery"
	watchPingEvery  = 15 * time.Second
)

// WatchTogetherCreateRequest starts a room for one media file.
type WatchTogetherCreateRequest struct {
	Path       string `json:"path"`
	PlayMethod string `json:"playMethod"`
}

// WatchTogetherMemberRequest joins or leaves with a client-held member id.
type WatchTogetherMemberRequest struct {
	MemberID string `json:"memberId"`
}

// WatchTogetherPlayheadRequest is one play, pause, or seek.
type WatchTogetherPlayheadRequest struct {
	MemberID        string  `json:"memberId"`
	Playing         bool    `json:"playing"`
	PositionSeconds float64 `json:"positionSeconds"`
}

// WatchTogetherRoom is the public room snapshot, including host play-grant URLs.
type WatchTogetherRoom struct {
	ID          string            `json:"id"`
	MediaPath   string            `json:"mediaPath"`
	PlayMethod  string            `json:"playMethod"`
	MasterURL   string            `json:"masterUrl,omitempty"`
	StreamURL   string            `json:"streamUrl,omitempty"`
	Status      string            `json:"status"`
	ExpiresAt   time.Time         `json:"expiresAt"`
	HostUserID  string            `json:"hostUserId"`
	MemberID    string            `json:"memberId,omitempty"`
	MemberCount int               `json:"memberCount"`
	Playhead    together.Playhead `json:"playhead"`
}

type watchMemberCount struct {
	MemberCount int `json:"memberCount"`
}

// createWatchTogether opens a room for a file the host can read.
//
//	@Summary		Create a watch-together room
//	@Description	Auth required. The host must be able to read the file. Returns the room URL id.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			body	body		WatchTogetherCreateRequest	true	"Media path and play method"
//	@Success		201		{object}	WatchTogetherRoom
//	@Failure		400		{object}	ErrorResponse
//	@Failure		401		{object}	ErrorResponse
//	@Failure		403		{object}	ErrorResponse
//	@Failure		404		{object}	ErrorResponse
//	@Router			/api/watch-together [post]
func (h *handler) createWatchTogether(c *gin.Context) {
	if !h.ensureMediaAuth(c) {
		return
	}

	user, ok := watchHostUser(c)
	if !ok {
		return
	}

	req, ok := watchCreateRequest(c)
	if !ok {
		return
	}

	if !h.ensureReadAccess(c, req.Path) {
		return
	}

	_, _, err := h.openVideoFile(req.Path)
	if err != nil {
		h.handlePathError(c, err, "failed to open file", "file not found", "path is not a file")

		return
	}

	if h.together == nil || h.playGrants == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: errPlaybackUnavailable})

		return
	}

	room, created := h.together.Create(user.ID, req.Path, req.PlayMethod, time.Now())
	if !created {
		c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: errPlaybackUnavailable})

		return
	}

	if !h.writeWatchRoom(c, room, room.HostMemberID, http.StatusCreated) {
		h.together.Close(room.ID)

		return
	}

	slog.Info("watch room created",
		slog.String("action", "watch_together.create"),
		slog.String("user_id", user.ID),
		slog.String("path", room.MediaPath),
		slog.Time("expires_at", room.ExpiresAt),
	)
}

// getWatchTogether returns the room. No login. The id is the secret.
//
//	@Summary		Get a watch-together room
//	@Description	Public. Unknown or expired ids are 404. delivery=hls starts the shared HLS job.
//	@Tags			media
//	@Produce		json
//	@Param			id			path		string	true	"Room id"
//	@Param			delivery	query		string	false	"hls starts the shared transcode"
//	@Success		200			{object}	WatchTogetherRoom
//	@Failure		404			{object}	ErrorResponse
//	@Router			/api/watch-together/{id} [get]
func (h *handler) getWatchTogether(c *gin.Context) {
	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	h.writeWatchRoom(c, room, "", http.StatusOK)
}

// joinWatchTogether adds the caller or refreshes a member id from this browser.
//
//	@Summary		Join a watch-together room
//	@Description	Public. Send the saved memberId to avoid counting a refresh twice. Cap is 8.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string						true	"Room id"
//	@Param			body	body		WatchTogetherMemberRequest	false	"Optional member id"
//	@Success		200		{object}	WatchTogetherRoom
//	@Failure		404		{object}	ErrorResponse
//	@Failure		409		{object}	ErrorResponse
//	@Router			/api/watch-together/{id}/join [post]
func (h *handler) joinWatchTogether(c *gin.Context) {
	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	memberID, ok := readWatchMemberID(c, true)
	if !ok {
		return
	}

	joined, memberID, err := h.together.Join(room.ID, memberID, time.Now())
	if err != nil {
		writeTogetherErr(c, err)

		return
	}

	h.writeWatchRoom(c, joined, memberID, http.StatusOK)
}

// leaveWatchTogether drops a guest. The host leaving deletes the room.
//
//	@Summary		Leave a watch-together room
//	@Description	Public. Host leave deletes the room. A repeated guest leave is a no-op.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			id		path	string						true	"Room id"
//	@Param			body	body	WatchTogetherMemberRequest	true	"Member id"
//	@Success		204
//	@Failure		400	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Router			/api/watch-together/{id}/leave [post]
func (h *handler) leaveWatchTogether(c *gin.Context) {
	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	memberID, ok := readWatchMemberID(c, false)
	if !ok {
		return
	}

	ended, err := h.together.Leave(room.ID, memberID, time.Now())
	if err != nil {
		writeTogetherErr(c, err)

		return
	}

	if ended {
		logWatchRoomEnded(room, "host_leave")
	}

	c.Status(http.StatusNoContent)
}

// endWatchTogether deletes the room. Only the host's login may call it.
//
//	@Summary		End a watch-together room
//	@Description	Auth required. The signed-in user must be the host. Logout does not end the room.
//	@Tags			media
//	@Produce		json
//	@Param			id	path	string	true	"Room id"
//	@Success		204
//	@Failure		401	{object}	ErrorResponse
//	@Failure		403	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Router			/api/watch-together/{id} [delete]
func (h *handler) endWatchTogether(c *gin.Context) {
	if !h.ensureMediaAuth(c) {
		return
	}

	user, ok := watchHostUser(c)
	if !ok {
		return
	}

	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	err := h.together.End(room.ID, user.ID, time.Now())
	if err != nil {
		writeTogetherErr(c, err)

		return
	}

	logWatchRoomEnded(room, "host_end")
	c.Status(http.StatusNoContent)
}

// updateWatchPlayhead stores the latest play, pause, or seek from a member.
//
//	@Summary		Update the shared playhead
//	@Description	Public to members. Latest update wins. Quality, audio, and subtitles are not accepted.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string							true	"Room id"
//	@Param			body	body		WatchTogetherPlayheadRequest	true	"Playhead"
//	@Success		200		{object}	together.Playhead
//	@Failure		400		{object}	ErrorResponse
//	@Failure		403		{object}	ErrorResponse
//	@Failure		404		{object}	ErrorResponse
//	@Router			/api/watch-together/{id}/playhead [post]
func (h *handler) updateWatchPlayhead(c *gin.Context) {
	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	var req WatchTogetherPlayheadRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return
	}

	memberID, valid := parseWatchMemberID(req.MemberID, false)
	if !valid || !validPlayheadPosition(req.PositionSeconds) {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return
	}

	head, err := h.together.UpdatePlayhead(room.ID, memberID, req.Playing, req.PositionSeconds, time.Now())
	if err != nil {
		writeTogetherErr(c, err)

		return
	}

	c.JSON(http.StatusOK, head)
}

// watchTogetherEvents is the server-sent playhead stream.
//
//	@Summary		Watch-together events
//	@Description	Public SSE. Events are playhead, members, and closed. No media bytes.
//	@Tags			media
//	@Produce		text/event-stream
//	@Param			id	path	string	true	"Room id"
//	@Success		200
//	@Failure		404	{object}	ErrorResponse
//	@Router			/api/watch-together/{id}/events [get]
func (h *handler) watchTogetherEvents(c *gin.Context) {
	room, ok := h.loadWatchRoom(c)
	if !ok {
		return
	}

	events, cancel := h.together.Subscribe(room.ID, time.Now())
	if events == nil {
		c.JSON(http.StatusNotFound, gin.H{errorKey: together.ErrNotFound.Error()})

		return
	}

	defer cancel()
	h.streamWatchEvents(c, room, events)
}

func (h *handler) streamWatchEvents(c *gin.Context, room together.Room, events <-chan together.Event) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	writeWatchEvent(c, together.EventPlayhead, room.Playhead)
	writeWatchEvent(c, together.EventMembers, watchMemberCount{MemberCount: room.MemberCount})
	c.Writer.Flush()

	ping := time.NewTicker(watchPingEvery)
	defer ping.Stop()

	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ping.C:
			if !writeWatchPing(c) {
				return
			}
		case event := <-events:
			if !writeWatchStreamEvent(c, event) {
				return
			}
		}
	}
}

func (h *handler) loadWatchRoom(c *gin.Context) (together.Room, bool) {
	roomID, ok := parseWatchRoomID(c.Param("id"))
	if !ok || h.together == nil {
		c.JSON(http.StatusNotFound, gin.H{errorKey: together.ErrNotFound.Error()})

		return together.Room{}, false
	}

	room, found := h.together.Get(roomID, time.Now())
	if !found {
		c.JSON(http.StatusNotFound, gin.H{errorKey: together.ErrNotFound.Error()})

		return together.Room{}, false
	}

	if !h.watchFileLive(room) {
		c.JSON(http.StatusNotFound, gin.H{errorKey: together.ErrNotFound.Error()})

		return together.Room{}, false
	}

	return room, true
}

func (h *handler) watchFileLive(room together.Room) bool {
	_, _, err := h.openVideoFile(room.MediaPath)
	if err == nil {
		return true
	}

	h.together.Close(room.ID)
	logWatchRoomEnded(room, "media_missing")

	return false
}

func (h *handler) writeWatchRoom(c *gin.Context, room together.Room, memberID string, status int) bool {
	body, ok := h.watchRoomBody(c, room, memberID)
	if !ok {
		return false
	}

	c.JSON(status, body)

	return true
}

func (h *handler) watchRoomBody(c *gin.Context, room together.Room, memberID string) (WatchTogetherRoom, bool) {
	filePath, info, err := h.openVideoFile(room.MediaPath)
	if err != nil {
		h.together.Close(room.ID)
		logWatchRoomEnded(room, "media_missing")
		c.JSON(http.StatusNotFound, gin.H{errorKey: together.ErrNotFound.Error()})

		return WatchTogetherRoom{}, false
	}

	masterURL, streamURL, ok := h.watchRoomURLs(c, room)
	if !ok {
		return WatchTogetherRoom{}, false
	}

	return WatchTogetherRoom{
		ID:          room.ID,
		MediaPath:   room.MediaPath,
		PlayMethod:  room.PlayMethod,
		MasterURL:   masterURL,
		StreamURL:   streamURL,
		Status:      h.watchDeliveryStatus(c, room, filePath, info),
		ExpiresAt:   room.ExpiresAt,
		HostUserID:  room.HostUserID,
		MemberID:    memberID,
		MemberCount: room.MemberCount,
		Playhead:    room.Playhead,
	}, true
}

func (h *handler) watchRoomURLs(c *gin.Context, room together.Room) (string, string, bool) {
	if h.playGrants == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: errPlaybackUnavailable})

		return "", "", false
	}

	hls := h.liveOrIssueGrant(room, room.HLSGrantID, playgrant.ModeHLS)
	direct := h.liveOrIssueGrant(room, room.DirectGrantID, playgrant.ModeDirect)
	if hls.ID == "" || direct.ID == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{errorKey: errPlaybackUnavailable})

		return "", "", false
	}

	if hls.ID != room.HLSGrantID || direct.ID != room.DirectGrantID {
		h.together.SetGrants(room.ID, hls.ID, direct.ID)
	}

	return playGrantPath(playgrant.ModeHLS, hls.ID), playGrantPath(playgrant.ModeDirect, direct.ID), true
}

func (h *handler) liveOrIssueGrant(room together.Room, existingID string, mode playgrant.Mode) playgrant.Grant {
	now := time.Now()
	if existingID != "" {
		grant, ok := h.playGrants.Lookup(existingID, now)
		if ok {
			return grant
		}
	}

	deadline := room.ExpiresAt
	playEnds := now.Add(h.playGrants.TTL())
	if playEnds.Before(deadline) {
		deadline = playEnds
	}

	grant, ok := h.playGrants.Issue(room.HostUserID, room.MediaPath, mode, now, deadline)
	if !ok {
		return playgrant.Grant{}
	}

	observability.RecordPlayGrantMint(string(mode))
	slog.Info("play grant minted",
		slog.String("action", "play.grant.mint"),
		slog.String("user_id", room.HostUserID),
		slog.String("path", room.MediaPath),
		slog.String("mode", string(mode)),
		slog.Time("expires_at", grant.ExpiresAt),
	)

	return grant
}

func (h *handler) watchDeliveryStatus(
	c *gin.Context,
	room together.Room,
	filePath string,
	info os.FileInfo,
) string {
	if !watchWantsHLS(c, room) {
		return string(transcode.StatusReady)
	}

	if h.transcode == nil {
		return string(transcode.StatusError)
	}

	cacheKey := h.transcode.CacheKey(filePath, info.ModTime().Unix(), info.Size())
	err := h.transcode.StartJob(c.Request.Context(), cacheKey, filePath)
	if err != nil {
		return string(transcode.StatusError)
	}

	return string(h.transcode.Status(cacheKey).Status)
}

func watchWantsHLS(c *gin.Context, room together.Room) bool {
	switch c.Query(watchDelivery) {
	case watchPlayHLS:
		return true
	case "direct":
		return false
	default:
		return room.PlayMethod != watchPlayDirect
	}
}

func watchHostUser(c *gin.Context) (auth.PublicUser, bool) {
	user, ok := currentUser(c)
	if !ok || user.ID == "" {
		c.JSON(http.StatusUnauthorized, gin.H{errorKey: authRequiredMessage})

		return auth.PublicUser{}, false
	}

	return user, true
}

func watchCreateRequest(c *gin.Context) (WatchTogetherCreateRequest, bool) {
	var req WatchTogetherCreateRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return WatchTogetherCreateRequest{}, false
	}

	req.Path = strings.Trim(req.Path, "/")
	if req.Path == "" {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidPathError})

		return WatchTogetherCreateRequest{}, false
	}

	req.PlayMethod = normalizeWatchPlayMethod(req.PlayMethod)

	return req, true
}

func normalizeWatchPlayMethod(raw string) string {
	if strings.TrimSpace(raw) == watchPlayDirect {
		return watchPlayDirect
	}

	return watchPlayHLS
}

func readWatchMemberID(c *gin.Context, allowEmpty bool) (string, bool) {
	if c.Request.ContentLength == 0 {
		if allowEmpty {
			return "", true
		}

		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return "", false
	}

	var req WatchTogetherMemberRequest
	err := c.ShouldBindJSON(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return "", false
	}

	memberID, ok := parseWatchMemberID(req.MemberID, allowEmpty)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{errorKey: invalidRequestBody})

		return "", false
	}

	return memberID, true
}

func parseWatchRoomID(raw string) (string, bool) {
	parsed, err := uuid.Parse(raw)
	if err != nil {
		return "", false
	}

	return parsed.String(), true
}

func parseWatchMemberID(raw string, allowEmpty bool) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", allowEmpty
	}

	parsed, err := uuid.Parse(raw)
	if err != nil {
		return "", false
	}

	return parsed.String(), true
}

func validPlayheadPosition(position float64) bool {
	if math.IsNaN(position) || math.IsInf(position, 0) {
		return false
	}

	return position >= 0
}

func writeTogetherErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, together.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{errorKey: err.Error()})
	case errors.Is(err, together.ErrFull):
		c.JSON(http.StatusConflict, gin.H{errorKey: err.Error()})
	case errors.Is(err, together.ErrNotHost), errors.Is(err, together.ErrNotMember):
		c.JSON(http.StatusForbidden, gin.H{errorKey: err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{errorKey: "watch room failed"})
	}
}

func writeWatchStreamEvent(c *gin.Context, event together.Event) bool {
	switch event.Kind {
	case together.EventPlayhead:
		writeWatchEvent(c, event.Kind, event.Playhead)
	case together.EventMembers:
		writeWatchEvent(c, event.Kind, watchMemberCount{MemberCount: event.MemberCount})
	case together.EventClosed:
		writeWatchEvent(c, event.Kind, struct{}{})
		c.Writer.Flush()

		return false
	default:
		return true
	}

	c.Writer.Flush()

	return true
}

func writeWatchEvent(c *gin.Context, name string, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}

	_, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", name, body)
	if err != nil {
		return
	}
}

func writeWatchPing(c *gin.Context) bool {
	_, err := fmt.Fprint(c.Writer, ": ping\n\n")
	if err != nil {
		return false
	}

	c.Writer.Flush()

	return true
}

func playGrantPath(mode playgrant.Mode, grantID string) string {
	switch mode {
	case playgrant.ModeDirect:
		return "/api/stream/g/" + grantID
	case playgrant.ModeHLS:
		return "/api/play/g/" + grantID + "/" + hlsMasterPlaylist
	default:
		return ""
	}
}

func newWatchTogetherStore(ttl time.Duration) *together.Store {
	store := together.NewStore(ttl)
	store.OnRoomCreated = observability.IncWatchTogetherRooms
	store.OnRoomClosed = observability.DecWatchTogetherRooms
	store.OnPlayhead = observability.RecordWatchTogetherPlayhead

	return store
}

func logWatchRoomEnded(room together.Room, reason string) {
	slog.Info("watch room ended",
		slog.String("action", "watch_together.end"),
		slog.String("user_id", room.HostUserID),
		slog.String("path", room.MediaPath),
		slog.String("reason", reason),
	)
}
