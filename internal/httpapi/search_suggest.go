package httpapi

import (
	"net/http"
	"sudoStream/internal/metadata"

	"github.com/gin-gonic/gin"
)

const searchSuggestLimit = 8

// Suggest indexed titles for the command palette.
//
//	@Summary		Suggest search titles
//	@Description	Returns up to eight title matches. No facets and no description-only hits.
//	@Tags			media
//	@Produce		json
//	@Param			q	query		string	true	"Search query"
//	@Success		200	{object}	SearchResponse
//	@Failure		401	{object}	ErrorResponse
//	@Failure		500	{object}	ErrorResponse
//	@Router			/api/search/suggest [get]
func (h *handler) searchSuggest(c *gin.Context) {
	if h.metadata == nil || h.access == nil {
		c.JSON(http.StatusServiceUnavailable, ErrorResponse{Error: "search unavailable"})

		return
	}

	user, ok := currentUser(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: authRequiredMessage})

		return
	}

	libraries, err := h.access.ListReadableLibraries(c.Request.Context(), user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: errListLibrariesFailed})

		return
	}

	page, err := h.metadata.Search(c.Request.Context(), libraries, metadata.SearchOptions{
		Query: c.Query("q"),
		Limit: searchSuggestLimit,
		Filters: metadata.SearchFilters{
			TitleOnly: true,
			UserID:    user.ID,
		},
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "search failed"})

		return
	}

	c.JSON(http.StatusOK, SearchResponse{
		Items: page.Hits,
		Total: len(page.Hits),
		Limit: searchSuggestLimit,
	})
}
