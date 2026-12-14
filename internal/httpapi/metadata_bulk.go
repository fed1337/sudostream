package httpapi

import (
	"log/slog"
	"net/http"
	"sudoStream/internal/access"
	"sudoStream/internal/metadata"
	"sudoStream/internal/observability"

	"github.com/gin-gonic/gin"
)

// patchMetadataBulk applies one metadata patch to each path.
//
//	@Summary		Bulk edit metadata
//	@Description	Applies the same patch to each video path. Paths that fail are listed in failed.
//	@Tags			media
//	@Accept			json
//	@Produce		json
//	@Param			body	body		metadataBulkRequest	true	"Paths and patch"
//	@Success		200		{object}	metadata.BulkResult
//	@Failure		400		{object}	ErrorResponse
//	@Failure		401		{object}	ErrorResponse
//	@Router			/api/metadata/bulk [post]
func (h *handler) patchMetadataBulk(c *gin.Context) {
	if h.metadata == nil {
		c.JSON(http.StatusServiceUnavailable, ErrorResponse{Error: errMetadataUnavailable})

		return
	}

	var body metadataBulkRequest
	err := c.ShouldBindJSON(&body)
	if err != nil || len(body.Paths) == 0 || body.Patch.Target == "" {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: invalidRequestBody})

		return
	}
	if len(body.Paths) > maxMediaBulkDelete {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: "too many paths"})

		return
	}

	user, ok := currentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: authRequiredMessage})

		return
	}

	allowed, result := h.allowedBulkPaths(c, body.Paths)

	if len(allowed) == 0 {
		c.JSON(http.StatusOK, result)

		return
	}

	saved, err := h.metadata.PatchMany(c.Request.Context(), allowed, body.Patch, user.ID)
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: err.Error()})

		return
	}
	result.OK = saved.OK
	result.Failed = append(result.Failed, saved.Failed...)

	observability.LogAction(c, "metadata.write.bulk",
		slog.Int("ok", len(result.OK)),
		slog.Int("failed", len(result.Failed)),
		slog.String("user_id", user.ID),
	)
	c.JSON(http.StatusOK, result)
}

type metadataBulkRequest struct {
	Paths []string              `json:"paths"`
	Patch metadata.PatchRequest `json:"patch"`
}

func (h *handler) allowedBulkPaths(c *gin.Context, paths []string) ([]string, metadata.BulkResult) {
	allowed := make([]string, 0, len(paths))
	result := metadata.BulkResult{OK: []string{}, Failed: []metadata.BulkFailure{}}
	for _, path := range paths {
		if !h.canUpdateQuiet(c, path) {
			result.Failed = append(result.Failed, metadata.BulkFailure{
				Path:  path,
				Error: errBulkDeleteForbidden.Error(),
			})

			continue
		}
		allowed = append(allowed, path)
	}

	return allowed, result
}

func (h *handler) canUpdateQuiet(c *gin.Context, rawPath string) bool {
	user, ok := currentUser(c)
	if !ok || h.access == nil {
		return true
	}

	canonical, err := access.CanonicalRelPath(rawPath)
	if err != nil {
		return false
	}
	allowed, err := h.access.CanUpdate(c.Request.Context(), user, canonical)

	return err == nil && allowed
}
