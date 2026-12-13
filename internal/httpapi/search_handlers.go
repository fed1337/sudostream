package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"sudoStream/internal/auth"
	"sudoStream/internal/mediafs"
	"sudoStream/internal/metadata"
	"sudoStream/internal/observability"
	"time"

	"github.com/gin-gonic/gin"
)

// SearchResponse is GET /api/search.
type SearchResponse struct {
	Items  []metadata.SearchHit  `json:"items"`
	Total  int                   `json:"total"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
	Facets metadata.SearchFacets `json:"facets"`
}

// Search indexed videos by filename and metadata.
//
//	@Summary		Search media
//	@Description	Finds indexed videos in readable libraries. Shows group unless a match is episode-specific.
//	@Tags			media
//	@Produce		json
//	@Param			q			query		string		true	"Search query"
//	@Param			limit		query		int			false	"Page size (default 28, max 100)"
//	@Param			offset		query		int			false	"Offset (default 0)"
//	@Param			kind		query		string		false	"Result shape: all, series, episode, film, file"
//	@Param			sort		query		string		false	"relevance, title, year, added, duration"
//	@Param			library		query		[]string	false	"Library slug, repeatable"
//	@Param			libraryType	query		string		false	"Library type"
//	@Param			fileType	query		[]string	false	"File type (only video is indexed)"
//	@Param			yearFrom	query		int			false	"Minimum catalog year"
//	@Param			yearTo		query		int			false	"Maximum catalog year"
//	@Param			show		query		string		false	"Show key; returns matching episodes of that show"
//	@Success		200			{object}	SearchResponse
//	@Failure		401			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Router			/api/search [get]
func (h *handler) searchMedia(c *gin.Context) {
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

	opts := parseSearchOptions(c)
	started := time.Now()
	page, err := h.metadata.Search(c.Request.Context(), libraries, opts)
	if err != nil {
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "search failed"})

		return
	}
	h.enrichSearchWatched(c, user, page.Hits)
	observability.RecordSearch(time.Since(started))
	slog.Debug("search",
		"query_len", len(opts.Query),
		"hits", page.Total,
		"duration", time.Since(started),
	)

	normalized := mediafs.NormalizePageOpts(mediafs.PageOpts{Limit: opts.Limit, Offset: opts.Offset})
	c.JSON(http.StatusOK, SearchResponse{
		Items:  page.Hits,
		Total:  page.Total,
		Limit:  normalized.Limit,
		Offset: normalized.Offset,
		Facets: page.Facets,
	})
}

func parseSearchOptions(c *gin.Context) metadata.SearchOptions {
	page := parsePageOpts(c)

	return metadata.SearchOptions{
		Query:        c.Query("q"),
		Kind:         c.Query("kind"),
		Sort:         c.Query("sort"),
		LibrarySlugs: c.QueryArray("library"),
		LibraryType:  c.Query("libraryType"),
		YearFrom:     parseOptionalInt(c.Query("yearFrom")),
		YearTo:       parseOptionalInt(c.Query("yearTo")),
		ShowKey:      c.Query("show"),
		FileTypes:    c.QueryArray("fileType"),
		Limit:        page.Limit,
		Offset:       page.Offset,
	}
}

func parseOptionalInt(raw string) *int {
	if raw == "" {
		return nil
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}

	return &parsed
}

func (h *handler) enrichSearchWatched(c *gin.Context, user auth.PublicUser, hits []metadata.SearchHit) {
	if h.watch == nil {
		return
	}

	groups := make(map[string][]int)
	for index, hit := range hits {
		if hit.Path == "" || hit.Kind == metadata.SearchHitSeries {
			continue
		}
		groups[hit.LibrarySlug] = append(groups[hit.LibrarySlug], index)
	}
	for _, indexes := range groups {
		paths := make([]string, len(indexes))
		for position, index := range indexes {
			paths[position] = hits[index].Path
		}
		flags, err := h.watch.WatchedForPaths(c.Request.Context(), user.ID, paths[0], paths)
		if err != nil {
			continue
		}
		for _, index := range indexes {
			watched := flags[hits[index].Path]
			hits[index].Watched = &watched
		}
	}
}
