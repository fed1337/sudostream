package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sudoStream/internal/trash"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/gin-gonic/gin"
)

func TestDeleteMediaBulk_PartialSuccess(t *testing.T) {
	t.Parallel()

	allure.Test(t, "bulk delete keeps going when one path fails", func(a *allure.Context) {
		t := a.T()
		gin.SetMode(gin.TestMode)

		root := t.TempDir()
		dirPath := filepath.Join(root, "movies")
		err := os.MkdirAll(dirPath, 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(dirPath, "clip.webm"), []byte("x"), 0o600)
		if err != nil {
			t.Fatalf("write file: %v", err)
		}

		media, err := newMediaAtRoot(t, root)
		if err != nil {
			t.Fatalf("media service: %v", err)
		}
		playHandler := &handler{
			media: media,
			trash: trash.NewService(media, newTrashMemoryStore(), nil, nil),
		}
		router := gin.New()
		router.POST("/api/media/delete", playHandler.deleteMediaBulk)

		body := []byte(`{"paths":["movies/clip.webm","movies/missing.webm"]}`)
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/media/delete",
			bytes.NewReader(body),
		)
		request.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var response MediaBulkDeleteResponse
		err = json.NewDecoder(recorder.Body).Decode(&response)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(response.OK) != 1 || len(response.Failed) != 1 {
			t.Fatalf("response=%+v", response)
		}

		empty := httptest.NewRecorder()
		emptyRequest := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/media/delete",
			strings.NewReader(`{"paths":[]}`),
		)
		emptyRequest.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(empty, emptyRequest)
		if empty.Code != http.StatusBadRequest {
			t.Fatalf("empty status=%d", empty.Code)
		}

		tooMany := httptest.NewRecorder()
		paths := make([]string, maxMediaBulkDelete+1)
		for i := range paths {
			paths[i] = "movies/clip.webm"
		}
		payload, err := json.Marshal(MediaBulkDeleteRequest{Paths: paths})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		tooManyRequest := httptest.NewRequestWithContext(
			context.Background(),
			http.MethodPost,
			"/api/media/delete",
			bytes.NewReader(payload),
		)
		tooManyRequest.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(tooMany, tooManyRequest)
		if tooMany.Code != http.StatusBadRequest {
			t.Fatalf("too many status=%d", tooMany.Code)
		}
	})
}
