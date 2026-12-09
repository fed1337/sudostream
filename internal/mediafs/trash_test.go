package mediafs_test

import (
	"errors"
	"os"
	"path/filepath"
	"sudoStream/internal/mediafs"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestService_MoveToTrashPreservesTree(t *testing.T) {
	t.Parallel()

	allure.Test(t, "MoveToTrash relocates a directory under trashRoot/<id>", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		trashRoot := t.TempDir()
		service, err := mediafs.NewWithTrash(root, trashRoot)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		dir := filepath.Join(root, "series", "show")
		err = os.MkdirAll(dir, 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(dir, "pilot.mkv"), []byte("video"), 0o600)
		if err != nil {
			t.Fatalf("write: %v", err)
		}

		itemID := "11111111-1111-1111-1111-111111111111"
		original, trashRel, err := service.MoveToTrash("series/show", itemID)
		if err != nil {
			t.Fatalf("move: %v", err)
		}
		if original != "series/show" {
			t.Fatalf("original: %q", original)
		}
		if trashRel != itemID+"/series/show" {
			t.Fatalf("trash rel: %q", trashRel)
		}

		_, err = os.Stat(filepath.Join(root, "series", "show"))
		if !os.IsNotExist(err) {
			t.Fatal("expected source gone")
		}
		_, err = os.Stat(filepath.Join(trashRoot, itemID, "series", "show", "pilot.mkv"))
		if err != nil {
			t.Fatalf("trashed file: %v", err)
		}
	})
}

func TestService_MoveToTrashRejectsRootAndTrash(t *testing.T) {
	t.Parallel()

	allure.Test(t, "MoveToTrash refuses media root and .trash paths", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		service, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		_, _, err = service.MoveToTrash("", "11111111-1111-1111-1111-111111111111")
		if !errors.Is(err, mediafs.ErrTrashForbidden) {
			t.Fatalf("root: %v", err)
		}

		err = os.MkdirAll(filepath.Join(root, ".trash", "x"), 0o750)
		if err != nil {
			t.Fatalf("mkdir trash: %v", err)
		}
		_, _, err = service.MoveToTrash(".trash", "11111111-1111-1111-1111-111111111111")
		if !errors.Is(err, mediafs.ErrTrashForbidden) {
			t.Fatalf("trash dir: %v", err)
		}
	})
}

func TestService_RestoreFromTrashAndConflict(t *testing.T) { //nolint:cyclop
	t.Parallel()

	allure.Test(t, "restore returns a file; collision is 409-class error", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		service, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		clip := filepath.Join(root, "movies", "clip.mp4")
		err = os.MkdirAll(filepath.Dir(clip), 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(clip, []byte("video"), 0o600)
		if err != nil {
			t.Fatalf("write: %v", err)
		}

		itemID := "22222222-2222-2222-2222-222222222222"
		_, trashRel, err := service.MoveToTrash("movies/clip.mp4", itemID)
		if err != nil {
			t.Fatalf("move: %v", err)
		}

		err = service.RestoreFromTrash("movies/clip.mp4", trashRel, itemID)
		if err != nil {
			t.Fatalf("restore: %v", err)
		}
		_, err = os.Stat(clip)
		if err != nil {
			t.Fatalf("restored: %v", err)
		}

		_, trashRel, err = service.MoveToTrash("movies/clip.mp4", itemID)
		if err != nil {
			t.Fatalf("move again: %v", err)
		}
		err = os.MkdirAll(filepath.Dir(clip), 0o750)
		if err != nil {
			t.Fatalf("mkdir dest: %v", err)
		}
		err = os.WriteFile(clip, []byte("other"), 0o600)
		if err != nil {
			t.Fatalf("write dest: %v", err)
		}
		err = service.RestoreFromTrash("movies/clip.mp4", trashRel, itemID)
		if !errors.Is(err, mediafs.ErrRestoreConflict) {
			t.Fatalf("conflict: %v", err)
		}
	})
}

func TestService_TrashInfoRoundTrip(t *testing.T) {
	t.Parallel()

	allure.Test(t, "info.json survives a trash item write/read", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		service, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		itemID := "33333333-3333-3333-3333-333333333333"
		info := mediafs.TrashInfo{
			ID:              itemID,
			OriginalRelPath: "movies/clip.mp4",
			TrashRelPath:    itemID + "/movies/clip.mp4",
			DeletedAt:       "2026-01-02T03:04:05Z",
		}
		err = service.WriteTrashInfo(itemID, info)
		if err != nil {
			t.Fatalf("write: %v", err)
		}

		got, err := service.ReadTrashInfo(itemID)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if got.OriginalRelPath != info.OriginalRelPath {
			t.Fatalf("got %+v", got)
		}

		ids, err := service.ListTrashItemIDs()
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		if len(ids) != 1 || ids[0] != itemID {
			t.Fatalf("ids: %v", ids)
		}
	})
}

func TestService_LegacyTrashRelPathPrefix(t *testing.T) {
	t.Parallel()

	allure.Test(t, "legacy .trash/<id>/… paths resolve under trashRoot", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		trashRoot := t.TempDir()
		service, err := mediafs.NewWithTrash(root, trashRoot)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		itemID := "55555555-5555-5555-5555-555555555555"
		legacyRel := ".trash/" + itemID + "/movies/clip.mp4"
		dest := filepath.Join(trashRoot, itemID, "movies")
		err = os.MkdirAll(dest, 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(dest, "clip.mp4"), []byte("video"), 0o600)
		if err != nil {
			t.Fatalf("write: %v", err)
		}

		got, err := service.TrashFilePath(legacyRel)
		if err != nil {
			t.Fatalf("TrashFilePath: %v", err)
		}
		want := filepath.Join(trashRoot, itemID, "movies", "clip.mp4")
		if got != want {
			t.Fatalf("path: got %q want %q", got, want)
		}
	})
}

func TestService_ListTrashTreeAndPartialOps(t *testing.T) {
	t.Parallel()

	allure.Test(t, "list trash tree, restore path, purge path, escape rejected", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		service, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("new service: %v", err)
		}

		dir := filepath.Join(root, "series", "show")
		err = os.MkdirAll(filepath.Join(dir, "S01"), 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(dir, "S01", "e1.mkv"), []byte("ep1"), 0o600)
		if err != nil {
			t.Fatalf("write e1: %v", err)
		}
		err = os.WriteFile(filepath.Join(dir, "poster.jpg"), []byte("img"), 0o600)
		if err != nil {
			t.Fatalf("write poster: %v", err)
		}

		itemID := "44444444-4444-4444-4444-444444444444"
		_, trashRel, err := service.MoveToTrash("series/show", itemID)
		if err != nil {
			t.Fatalf("move: %v", err)
		}
		err = service.WriteTrashInfo(itemID, mediafs.TrashInfo{
			ID: itemID, OriginalRelPath: "series/show", TrashRelPath: trashRel,
		})
		if err != nil {
			t.Fatalf("info: %v", err)
		}

		tree, err := service.ListTrashTree(itemID, trashRel, "")
		if err != nil || !tree.IsDir || len(tree.Children) != 2 {
			t.Fatalf("root tree: %+v err=%v", tree, err)
		}

		_, err = service.ListTrashTree(itemID, trashRel, "../..")
		if !errors.Is(err, mediafs.ErrInvalidPath) {
			t.Fatalf("escape: %v", err)
		}

		err = service.RestoreTrashPath(itemID, "series/show", trashRel, "poster.jpg")
		if err != nil {
			t.Fatalf("restore poster: %v", err)
		}
		_, err = os.Stat(filepath.Join(root, "series", "show", "poster.jpg"))
		if err != nil {
			t.Fatalf("poster restored: %v", err)
		}

		err = service.PurgeTrashPath(itemID, trashRel, "S01/e1.mkv")
		if err != nil {
			t.Fatalf("purge e1: %v", err)
		}
		empty, err := service.TrashItemOnlyInfoLeft(itemID)
		if err != nil || !empty {
			t.Fatalf("exhausted: empty=%v err=%v", empty, err)
		}
	})
}
