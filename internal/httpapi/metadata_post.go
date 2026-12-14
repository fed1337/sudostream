package httpapi

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// postMetadata routes POST /api/metadata/*path. Gin allows only one POST tree
// under /metadata, so bulk and per-file write-job share this wildcard.
func (h *handler) postMetadata(c *gin.Context) {
	pathParam := strings.TrimPrefix(c.Param("path"), "/")
	switch {
	case pathParam == "bulk":
		h.patchMetadataBulk(c)
	case strings.HasSuffix(pathParam, strings.TrimPrefix(writeJobSuffix, "/")):
		h.postMetadataWriteJob(c)
	default:
		c.JSON(http.StatusNotFound, ErrorResponse{Error: errNotFound})
	}
}
