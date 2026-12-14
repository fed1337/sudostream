package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sudoStream/internal/access"
	"sudoStream/internal/metadata"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestMetadata_Schema(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "metadata schema is served on the metadata wildcard", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)
		ctx := context.Background()
		router, _, _ := newMetadataTestRouter(t)
		token := adminAccessToken(ctx, t, router)

		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/metadata/schema", nil)
		setBearerAuth(request, token)
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("schema: %d %s", recorder.Code, recorder.Body.String())
		}
		if !bytes.Contains(recorder.Body.Bytes(), []byte(`"key":"title"`)) {
			t.Fatalf("schema body: %s", recorder.Body.String())
		}
	})
}

func TestMetadata_ServiceUnavailable(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"metadata routes report 503 when the service is not wired",
		func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)
			ctx := context.Background()
			router := newAuthTestRouter(t)
			adminToken := adminAccessToken(ctx, t, router)

			getRecorder := httptest.NewRecorder()
			getRequest := httptest.NewRequestWithContext(
				ctx, http.MethodGet, "/api/metadata/series/S01E01.mkv", nil,
			)
			setBearerAuth(getRequest, adminToken)
			router.ServeHTTP(getRecorder, getRequest)
			if getRecorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("get metadata: %d %s", getRecorder.Code, getRecorder.Body.String())
			}

			patchRecorder := httptest.NewRecorder()
			patchRequest := httptest.NewRequestWithContext(
				ctx,
				http.MethodPatch,
				"/api/metadata/series/S01E01.mkv",
				bytes.NewReader([]byte(`{"target":"override","fields":{}}`)),
			)
			patchRequest.Header.Set("Content-Type", "application/json")
			setBearerAuth(patchRequest, adminToken)
			router.ServeHTTP(patchRecorder, patchRequest)
			if patchRecorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("patch metadata: %d %s", patchRecorder.Code, patchRecorder.Body.String())
			}

			bulkRecorder := httptest.NewRecorder()
			bulkRequest := httptest.NewRequestWithContext(
				ctx,
				http.MethodPost,
				"/api/metadata/bulk",
				bytes.NewReader([]byte(`{"paths":["series/S01E01.mkv"],"patch":{"target":"override","fields":{}}}`)),
			)
			bulkRequest.Header.Set("Content-Type", "application/json")
			setBearerAuth(bulkRequest, adminToken)
			router.ServeHTTP(bulkRecorder, bulkRequest)
			if bulkRecorder.Code != http.StatusServiceUnavailable {
				t.Fatalf("bulk metadata: %d %s", bulkRecorder.Code, bulkRecorder.Body.String())
			}
		},
	)
}

func TestMetadata_PatchBadRequests(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(
		t,
		"patch metadata rejects malformed body, target, and values",
		func(a *allure.Context) {
			t := a.T()
			gin.SetMode(gin.TestMode)
			ctx := context.Background()
			router, root, _ := newMetadataTestRouter(t)
			adminToken := adminAccessToken(ctx, t, router)

			err := os.MkdirAll(filepath.Join(root, testSeriesRelPath), 0o750)
			if err != nil {
				t.Fatalf("mkdir library: %v", err)
			}
			videoPath := filepath.Join(root, testSeriesRelPath, "S01E01.mkv")
			err = os.WriteFile(videoPath, []byte("fake-video"), 0o600)
			if err != nil {
				t.Fatalf("write video: %v", err)
			}

			registerMediaLibrariesHTTP(ctx, t, router, root)
			libraries := listLibraries(t, router)
			if len(libraries) == 0 {
				t.Fatal("expected library after sync")
			}
			patchTypeHTTP(
				ctx,
				t,
				router,
				adminToken,
				libraries[0].ID,
				string(access.LibraryTypeSeries),
			)

			relPath := testSeriesRelPath + "/S01E01.mkv"
			cases := []struct {
				name string
				body string
			}{
				{name: "malformed json", body: `{"target":`},
				{name: "invalid target", body: `{"target":"bogus","fields":{}}`},
				{
					name: "invalid patch value",
					body: `{"target":"override","fields":{"season":"nope"}}`,
				},
			}

			for _, testCase := range cases {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequestWithContext(
					ctx,
					http.MethodPatch,
					"/api/metadata/"+relPath,
					bytes.NewReader([]byte(testCase.body)),
				)
				request.Header.Set("Content-Type", "application/json")
				setBearerAuth(request, adminToken)
				router.ServeHTTP(recorder, request)
				if recorder.Code != http.StatusBadRequest {
					t.Fatalf("%s: expected 400, got %d %s",
						testCase.name, recorder.Code, recorder.Body.String())
				}
			}
		},
	)
}

func TestMetadata_Bulk(t *testing.T) {
	if os.Getenv("SUDOSTREAM_DATABASE_URL") == "" {
		t.Skip("SUDOSTREAM_DATABASE_URL not set")
	}

	allure.Test(t, "bulk metadata edit applies one override and reports rejected paths", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)
		ctx := context.Background()
		router, root, _ := newMetadataTestRouter(t)
		adminToken := adminAccessToken(ctx, t, router)

		err := os.MkdirAll(filepath.Join(root, testSeriesRelPath), 0o750)
		if err != nil {
			t.Fatalf("mkdir library: %v", err)
		}
		videoPath := filepath.Join(root, testSeriesRelPath, "S01E01.mkv")
		err = os.WriteFile(videoPath, []byte("fake-video"), 0o600)
		if err != nil {
			t.Fatalf("write video: %v", err)
		}
		registerMediaLibrariesHTTP(ctx, t, router, root)
		libraries := listLibraries(t, router)
		if len(libraries) == 0 {
			t.Fatal("expected library after sync")
		}
		patchTypeHTTP(ctx, t, router, adminToken, libraries[0].ID, string(access.LibraryTypeSeries))

		relPath := testSeriesRelPath + "/S01E01.mkv"
		postBulk := func(body []byte) *httptest.ResponseRecorder {
			t.Helper()
			recorder := httptest.NewRecorder()
			request := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/metadata/bulk", bytes.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			setBearerAuth(request, adminToken)
			router.ServeHTTP(recorder, request)

			return recorder
		}

		if recorder := postBulk([]byte(`{"paths":`)); recorder.Code != http.StatusBadRequest {
			t.Fatalf("malformed bulk: %d %s", recorder.Code, recorder.Body.String())
		}
		if recorder := postBulk([]byte(`{"paths":[],"patch":{"target":"override","fields":{}}}`)); recorder.Code != http.StatusBadRequest {
			t.Fatalf("empty bulk: %d %s", recorder.Code, recorder.Body.String())
		}

		tooMany := make([]string, maxMediaBulkDelete+1)
		for index := range tooMany {
			tooMany[index] = fmt.Sprintf("series/ep-%d.mkv", index)
		}
		tooManyBody, err := json.Marshal(metadataBulkRequest{
			Paths: tooMany,
			Patch: metadata.PatchRequest{Target: metadata.PatchTargetOverride},
		})
		if err != nil {
			t.Fatalf("marshal too many: %v", err)
		}
		if recorder := postBulk(tooManyBody); recorder.Code != http.StatusBadRequest {
			t.Fatalf("too many paths: %d %s", recorder.Code, recorder.Body.String())
		}

		rejected := postBulk([]byte(`{"paths":["%zz.mkv"],"patch":{"target":"override","fields":{"title":"x"}}}`))
		if rejected.Code != http.StatusOK || !bytes.Contains(rejected.Body.Bytes(), []byte("forbidden")) {
			t.Fatalf("rejected path: %d %s", rejected.Code, rejected.Body.String())
		}

		saved := postBulk([]byte(`{"paths":["` + relPath + `"],"patch":{"target":"override","fields":{"title":"Bulk Title"}}}`))
		if saved.Code != http.StatusOK || !bytes.Contains(saved.Body.Bytes(), []byte(relPath)) {
			t.Fatalf("bulk save: %d %s", saved.Code, saved.Body.String())
		}

		getRecorder := httptest.NewRecorder()
		getRequest := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/metadata/"+relPath, nil)
		setBearerAuth(getRequest, adminToken)
		router.ServeHTTP(getRecorder, getRequest)
		if getRecorder.Code != http.StatusOK || !bytes.Contains(getRecorder.Body.Bytes(), []byte("Bulk Title")) {
			t.Fatalf("bulk title: %d %s", getRecorder.Code, getRecorder.Body.String())
		}
	})
}
