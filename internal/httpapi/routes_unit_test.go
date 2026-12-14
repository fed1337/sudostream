package httpapi

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"sudoStream/internal/auth"
	"sudoStream/internal/mediafs"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

var errRoutesUnitTestInternal = errors.New("routes unit test internal error")

func TestClampInt_ParsesAndBoundsValues(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		raw  string
		want int
	}{
		{name: "empty uses fallback", raw: "", want: 5},
		{name: "invalid uses fallback", raw: "abc", want: 5},
		{name: "below min clamps", raw: "0", want: 1},
		{name: "above max clamps", raw: "99", want: 10},
		{name: "in range", raw: "7", want: 7},
	} {
		allure.Test(t, "clampInt parses integers and applies bounds — "+tc.name, func(a *allure.Context) {
			t := a.T()
			if got := clampInt(tc.raw, 5, 1, 10); got != tc.want {
				t.Fatalf("clampInt(%q)=%d want %d", tc.raw, got, tc.want)
			}
		})
	}
}

func TestHandlePathError_MapsKnownErrors(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"handlePathError maps filesystem and validation errors",
		func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)

			cases := []struct {
				name       string
				err        error
				wantStatus int
			}{
				{catalogMissingSlug, os.ErrNotExist, http.StatusNotFound},
				{"outside root", mediafs.ErrPathOutsideRoot, http.StatusBadRequest},
				{"invalid path", mediafs.ErrInvalidPath, http.StatusBadRequest},
				{"invalid type", fs.ErrInvalid, http.StatusBadRequest},
				{"internal", errRoutesUnitTestInternal, http.StatusInternalServerError},
			}

			for _, testCase := range cases {
				recorder := httptest.NewRecorder()
				ctx, _ := gin.CreateTestContext(recorder)
				ctx.Request = httptest.NewRequestWithContext(
					context.Background(),
					http.MethodGet,
					"/",
					nil,
				)

				handler := &handler{}
				handler.handlePathError(
					ctx,
					testCase.err,
					"internal",
					catalogMissingSlug,
					"invalid type",
				)

				if recorder.Code != testCase.wantStatus {
					t.Fatalf(
						"%s: got status %d want %d",
						testCase.name,
						recorder.Code,
						testCase.wantStatus,
					)
				}
			}
		},
	)
}

func TestCleanupDeletedMedia_RemovesTranscodeCache(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"cleanupDeletedMedia clears transcode cache for deleted files",
		func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)

			fixture := newPlayTestFixture(t, playTestSampleRel)
			fixture.writeReadyCache(t)

			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequestWithContext(
				context.Background(),
				http.MethodDelete,
				"/api/media/"+fixture.rel,
				nil,
			)

			playHandler := &handler{transcode: fixture.transcode}
			playHandler.cleanupDeletedMedia(ctx, fixture.rel, fixture.abs, fixture.info)

			_, statErr := os.Stat(fixture.cacheDir())
			if !os.IsNotExist(statErr) {
				t.Fatal("expected transcode cache removed")
			}
		},
	)
}

func TestEnrichItemsPermissions_RecursesWithoutAccess(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"enrichItemsPermissions recurses without granting delete when access is nil",
		func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)

			playHandler := &handler{}
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Request = httptest.NewRequestWithContext(
				context.Background(),
				http.MethodGet,
				"/api/browse",
				nil,
			)

			items := []mediafs.Item{
				{
					Name: "Demo",
					Path: "series/Demo",
					Children: []mediafs.Item{
						{Name: "S01E01.mkv", Path: "series/Demo/S01E01.mkv"},
					},
				},
			}

			enriched := playHandler.enrichItemsPermissions(ctx, auth.PublicUser{}, items)
			if enriched[0].Actions.CanDelete {
				t.Fatal("expected parent canDelete false")
			}
			if enriched[0].Children[0].Actions.CanDelete {
				t.Fatal("expected nested canDelete false without access service")
			}
		},
	)
}

func TestMediaDeleteRoute_DoesNotConflictWithWildcard(t *testing.T) {
	t.Parallel()

	allure.Test(t, "bulk delete route sits beside the media wildcard", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)
		router := gin.New()
		router.POST("/api/media/delete", func(c *gin.Context) { c.Status(http.StatusOK) })
		router.DELETE("/api/media/*path", func(c *gin.Context) { c.Status(http.StatusNoContent) })

		bulk := httptest.NewRecorder()
		router.ServeHTTP(bulk, httptest.NewRequest(http.MethodPost, "/api/media/delete", nil))
		if bulk.Code != http.StatusOK {
			t.Fatalf("bulk status=%d", bulk.Code)
		}

		one := httptest.NewRecorder()
		router.ServeHTTP(one, httptest.NewRequest(http.MethodDelete, "/api/media/shows/a.mkv", nil))
		if one.Code != http.StatusNoContent {
			t.Fatalf("delete status=%d", one.Code)
		}
	})
}
