package httpapi

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
	"sudoStream/internal/observability"

	"github.com/gin-gonic/gin"
)

var errBulkDeleteForbidden = errors.New("forbidden")

const maxMediaBulkDelete = 100

// MediaBulkDeleteRequest is POST /api/media/delete.
type MediaBulkDeleteRequest struct {
	Paths []string `json:"paths"`
}

// MediaBulkDeleteFailure is one path the bulk delete could not remove.
type MediaBulkDeleteFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// MediaBulkDeleteResponse is a partial-success payload.
type MediaBulkDeleteResponse struct {
	OK     []string                 `json:"ok"`
	Failed []MediaBulkDeleteFailure `json:"failed"`
}

// deleteMediaBulk moves up to 100 paths into the recycle bin.
//
//	@Summary		Delete media paths
//	@Description	Moves each path into trash. Paths the caller cannot delete are reported in failed.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			body	body		MediaBulkDeleteRequest	true	"Paths"
//	@Success		200		{object}	MediaBulkDeleteResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		401		{object}	ErrorResponse
//	@Router			/api/media/delete [post]
func (h *handler) deleteMediaBulk(c *gin.Context) {
	var body MediaBulkDeleteRequest
	err := c.ShouldBindJSON(&body)
	if err != nil || len(body.Paths) == 0 {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "paths required"})

		return
	}
	if len(body.Paths) > maxMediaBulkDelete {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "too many paths"})

		return
	}

	response := MediaBulkDeleteResponse{
		OK:     []string{},
		Failed: []MediaBulkDeleteFailure{},
	}
	for _, path := range body.Paths {
		err := h.deleteOneMedia(c, path)
		if err != nil {
			response.Failed = append(response.Failed, MediaBulkDeleteFailure{
				Path:  path,
				Error: bulkDeleteError(err),
			})

			continue
		}
		response.OK = append(response.OK, path)
	}

	observability.RecordMediaBulkDeletePaths(len(response.OK), len(response.Failed))
	observability.LogAction(c, "media.delete.bulk",
		slog.Int("ok", len(response.OK)),
		slog.Int("failed", len(response.Failed)),
	)
	c.JSON(http.StatusOK, response)
}

func (h *handler) deleteOneMedia(c *gin.Context, pathParam string) error {
	if !h.canDeleteQuiet(c, pathParam) {
		return errBulkDeleteForbidden
	}
	if h.trash != nil {
		userID := ""
		if user, ok := currentUser(c); ok {
			userID = user.ID
		}
		_, err := h.trash.Move(c.Request.Context(), pathParam, userID)
		if err != nil {
			return fmt.Errorf("move media to trash: %w", err)
		}

		return nil
	}

	filePath, info, err := h.statMediaPath(pathParam)
	if err != nil {
		return err
	}
	err = h.media.Delete(pathParam, true)
	if err != nil {
		return fmt.Errorf("delete media: %w", err)
	}
	h.cleanupDeletedMedia(c, pathParam, filePath, info)

	return nil
}

func (h *handler) canDeleteQuiet(c *gin.Context, rawPath string) bool {
	user, ok := currentUser(c)
	if !ok || h.access == nil {
		return true
	}

	canonical, err := access.CanonicalRelPath(rawPath)
	if err != nil {
		return false
	}
	allowed, err := h.access.CanDelete(c.Request.Context(), user, canonical)

	return err == nil && allowed
}

func bulkDeleteError(err error) string {
	switch {
	case errors.Is(err, errBulkDeleteForbidden):
		return "forbidden"
	case errors.Is(err, mediafs.ErrTrashForbidden), errors.Is(err, mediafs.ErrDeleteReadOnly):
		return "read only"
	case errors.Is(err, os.ErrNotExist), errors.Is(err, mediafs.ErrPathOutsideRoot):
		return errNotFound
	default:
		return "delete failed"
	}
}
