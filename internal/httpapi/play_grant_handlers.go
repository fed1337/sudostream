package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"sudoStream/internal/mediafs"
	"sudoStream/internal/observability"
	"sudoStream/internal/playgrant"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	playGrantContextKey  = "playGrant"
	errPlayGrantNotFound = "play grant not found"
)

func (h *handler) ensureMediaAuth(c *gin.Context) bool {
	if h.auth == nil {
		return true
	}

	if _, ok := currentUser(c); ok {
		return true
	}

	jwtMiddleware(h.auth)(c)

	return !c.IsAborted()
}

func (h *handler) servePlayGrant(c *gin.Context, id, resource string) {
	grant, ok := h.lookupPlayGrant(c, id, playgrant.ModeHLS)
	if !ok {
		return
	}

	c.Set(playGrantContextKey, true)
	h.servePlayMedia(c, grant.MediaPath, resource)
}

func (h *handler) serveStreamGrant(c *gin.Context, id, resource string) {
	if resource != "" {
		c.JSON(http.StatusNotFound, gin.H{errorKey: errPlayGrantNotFound})

		return
	}

	grant, ok := h.lookupPlayGrant(c, id, playgrant.ModeDirect)
	if !ok {
		return
	}

	h.streamFile(c, grant.MediaPath)
}

func (h *handler) lookupPlayGrant(c *gin.Context, id string, mode playgrant.Mode) (playgrant.Grant, bool) {
	if h.playGrants == nil {
		c.JSON(http.StatusNotFound, gin.H{errorKey: errPlayGrantNotFound})

		return playgrant.Grant{}, false
	}

	grant, ok := h.playGrants.Lookup(id, time.Now())
	if !ok || grant.Mode != mode {
		c.JSON(http.StatusNotFound, gin.H{errorKey: errPlayGrantNotFound})

		return playgrant.Grant{}, false
	}

	if !h.attachGrantUser(c, grant.UserID) {
		c.JSON(http.StatusNotFound, gin.H{errorKey: errPlayGrantNotFound})

		return playgrant.Grant{}, false
	}

	return grant, true
}

func (h *handler) attachGrantUser(c *gin.Context, userID string) bool {
	if userID == "" || h.auth == nil {
		return true
	}

	user, err := h.auth.PublicUserByID(c.Request.Context(), userID)
	if err != nil {
		return false
	}

	c.Set(userContextKey, user)
	c.Set(observability.UserIDKey, user.ID)

	return true
}

func (h *handler) playbackMasterURL(c *gin.Context, mediaPath string) string {
	if url, ok := h.mintPlayGrantURL(c, mediaPath, playgrant.ModeHLS); ok {
		return url
	}

	return "/api/play/" + mediafs.EscapePathSegments(mediaPath) + "/" + hlsMasterPlaylist
}

func (h *handler) playbackStreamURL(c *gin.Context, mediaPath string) string {
	if url, ok := h.mintPlayGrantURL(c, mediaPath, playgrant.ModeDirect); ok {
		return url
	}

	return "/api/stream/" + mediafs.EscapePathSegments(mediaPath)
}

func (h *handler) mintPlayGrantURL(c *gin.Context, mediaPath string, mode playgrant.Mode) (string, bool) {
	if h.playGrants == nil {
		return "", false
	}

	userID := ""
	if user, ok := currentUser(c); ok {
		userID = user.ID
	}

	grant, created := h.playGrants.Mint(userID, mediaPath, mode, time.Now())
	if grant.ID == "" {
		return "", false
	}

	if created {
		observability.RecordPlayGrantMint(string(mode))
		slog.Info("play grant minted",
			slog.String("action", "play.grant.mint"),
			slog.String("user_id", userID),
			slog.String("path", strings.Trim(mediaPath, "/")),
			slog.String("mode", string(mode)),
			slog.Time("expires_at", grant.ExpiresAt),
		)
	}

	switch mode {
	case playgrant.ModeDirect:
		return "/api/stream/g/" + grant.ID, true
	case playgrant.ModeHLS:
		return "/api/play/g/" + grant.ID + "/" + hlsMasterPlaylist, true
	default:
		return "", false
	}
}

func playGrantRequest(c *gin.Context) bool {
	_, granted := c.Get(playGrantContextKey)

	return granted
}
