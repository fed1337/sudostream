package trash

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sudoStream/internal/mediafs"
	"sync"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

type memoryStore struct {
	mu    sync.Mutex
	items map[string]Item
}

func newMemoryStore() *memoryStore {
	return &memoryStore{items: map[string]Item{}}
}

func (m *memoryStore) Insert(_ context.Context, item Item) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[item.ID] = item

	return nil
}

func (m *memoryStore) Get(_ context.Context, id string) (Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item, ok := m.items[id]
	if !ok {
		return Item{}, ErrNotFound
	}

	return item, nil
}

func (m *memoryStore) List(_ context.Context) ([]Item, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Item, 0, len(m.items))
	for _, item := range m.items {
		out = append(out, item)
	}

	return out, nil
}

func (m *memoryStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.items, id)

	return nil
}

func (m *memoryStore) OriginalPrefixes(_ context.Context) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.items))
	for _, item := range m.items {
		out = append(out, item.OriginalRelPath)
	}

	return out, nil
}

type memoryKV struct {
	raw []byte
}

func (m *memoryKV) GetSettingValue(_ context.Context, _ string) ([]byte, error) {
	if len(m.raw) == 0 {
		return nil, os.ErrNotExist
	}

	return m.raw, nil
}

func (m *memoryKV) SaveSettingValue(_ context.Context, _ string, value []byte) error {
	m.raw = append([]byte(nil), value...)

	return nil
}

func TestService_MoveRestoreDeleteForever(t *testing.T) { //nolint:cyclop
	t.Parallel()

	allure.Test(
		t,
		"trash move hides a file; restore puts it back; forever removes it",
		func(a *allure.Context) {
			t := a.T()
			root := t.TempDir()
			media, err := mediafs.New(root)
			if err != nil {
				t.Fatalf("media: %v", err)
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

			svc := NewService(media, newMemoryStore(), nil, &memoryKV{})
			ctx := context.Background()
			item, err := svc.Move(ctx, "movies/clip.mp4", "")
			if err != nil {
				t.Fatalf("move: %v", err)
			}
			_, err = os.Stat(clip)
			if !os.IsNotExist(err) {
				t.Fatal("expected source gone")
			}

			prefixes, err := svc.OriginalPrefixes(ctx)
			if err != nil || len(prefixes) != 1 || prefixes[0] != "movies/clip.mp4" {
				t.Fatalf("prefixes: %v %v", prefixes, err)
			}

			_, err = svc.Restore(ctx, item.ID)
			if err != nil {
				t.Fatalf("restore: %v", err)
			}
			_, err = os.Stat(clip)
			if err != nil {
				t.Fatalf("restored: %v", err)
			}

			item, err = svc.Move(ctx, "movies/clip.mp4", "")
			if err != nil {
				t.Fatalf("move 2: %v", err)
			}
			err = svc.DeleteForever(ctx, item.ID)
			if err != nil {
				t.Fatalf("forever: %v", err)
			}
			_, err = os.Stat(clip)
			if !os.IsNotExist(err) {
				t.Fatal("expected gone forever")
			}
			_, err = os.Stat(filepath.Join(root, mediafs.TrashDirName, item.ID))
			if !os.IsNotExist(err) {
				t.Fatal("expected trash dir gone")
			}
		},
	)
}

func TestService_PurgeExpiredNoopWhenRetentionOff(t *testing.T) {
	t.Parallel()

	allure.Test(t, "purge runs only when retention is enabled", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		media, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("media: %v", err)
		}
		err = os.MkdirAll(filepath.Join(root, "movies"), 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(root, "movies", "clip.mp4"), []byte("x"), 0o600)
		if err != nil {
			t.Fatalf("write: %v", err)
		}

		store := newMemoryStore()
		settingsKV := &memoryKV{}
		svc := NewService(media, store, nil, settingsKV)
		ctx := context.Background()
		item, err := svc.Move(ctx, "movies/clip.mp4", "")
		if err != nil {
			t.Fatalf("move: %v", err)
		}

		purged, err := svc.PurgeExpired(ctx)
		if err != nil || purged != 0 {
			t.Fatalf("purge default: n=%d err=%v", purged, err)
		}

		err = settingsKV.SaveSettingValue(ctx, settingsKey, []byte(`{"enabled":false,"retentionDays":1}`))
		if err != nil {
			t.Fatalf("save settings: %v", err)
		}
		item.DeletedAt = time.Now().UTC().Add(-48 * time.Hour)
		store.items[item.ID] = item

		purged, err = svc.PurgeExpired(ctx)
		if err != nil || purged != 0 {
			t.Fatalf("purge disabled: n=%d err=%v", purged, err)
		}

		err = settingsKV.SaveSettingValue(ctx, settingsKey, []byte(`{"enabled":true,"retentionDays":1}`))
		if err != nil {
			t.Fatalf("enable settings: %v", err)
		}

		purged, err = svc.PurgeExpired(ctx)
		if err != nil || purged != 1 {
			t.Fatalf("purge expired: n=%d err=%v", purged, err)
		}
	})
}

func TestNormalizeSettings(t *testing.T) {
	t.Parallel()

	allure.Test(t, "retentionDays must be >= 1", func(a *allure.Context) {
		t := a.T()
		got, err := NormalizeSettings(Settings{RetentionDays: 1})
		if err != nil || got.RetentionDays != 1 {
			t.Fatalf("one: %v %+v", err, got)
		}
		_, err = NormalizeSettings(Settings{RetentionDays: 0})
		if err == nil {
			t.Fatal("expected invalid zero")
		}
		_, err = NormalizeSettings(Settings{RetentionDays: -1})
		if err == nil {
			t.Fatal("expected invalid negative")
		}
	})
}

type recordingCleaner struct {
	last        Item
	softDeletes []Item
	restores    []Item
}

func (r *recordingCleaner) OnSoftDelete(_ context.Context, item Item) error {
	r.softDeletes = append(r.softDeletes, item)

	return nil
}

func (r *recordingCleaner) OnRestore(_ context.Context, item Item) error {
	r.restores = append(r.restores, item)

	return nil
}

func (r *recordingCleaner) OnPermanentDelete(_ context.Context, item Item) error {
	r.last = item

	return nil
}

func TestService_RestoreManyAndRestoreAll(t *testing.T) {
	t.Parallel()

	allure.Test(t, "restore many and restore all collect partial failures", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		media, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("media: %v", err)
		}
		err = os.MkdirAll(filepath.Join(root, "movies"), 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		err = os.WriteFile(filepath.Join(root, "movies", "a.mp4"), []byte("a"), 0o600)
		if err != nil {
			t.Fatalf("write a: %v", err)
		}
		err = os.WriteFile(filepath.Join(root, "movies", "b.mp4"), []byte("b"), 0o600)
		if err != nil {
			t.Fatalf("write b: %v", err)
		}

		svc := NewService(media, newMemoryStore(), nil, nil)
		ctx := context.Background()
		itemA, err := svc.Move(ctx, "movies/a.mp4", "user-1")
		if err != nil {
			t.Fatalf("move a: %v", err)
		}
		itemB, err := svc.Move(ctx, "movies/b.mp4", "user-1")
		if err != nil {
			t.Fatalf("move b: %v", err)
		}

		many := svc.RestoreMany(ctx, []string{itemA.ID, "missing-id", itemA.ID})
		if len(many.OK) != 1 || many.OK[0] != itemA.ID {
			t.Fatalf("restore many ok: %+v", many.OK)
		}
		if len(many.Failed) != 1 || many.Failed[0].ID != "missing-id" {
			t.Fatalf("restore many failed: %+v", many.Failed)
		}
		_, err = os.Stat(filepath.Join(root, "movies", "a.mp4"))
		if err != nil {
			t.Fatalf("a restored: %v", err)
		}

		all, err := svc.RestoreAll(ctx)
		if err != nil {
			t.Fatalf("restore all: %v", err)
		}
		if len(all.OK) != 1 || all.OK[0] != itemB.ID {
			t.Fatalf("restore all ok: %+v", all.OK)
		}
		_, err = os.Stat(filepath.Join(root, "movies", "b.mp4"))
		if err != nil {
			t.Fatalf("b restored: %v", err)
		}

		purge := svc.DeleteForeverMany(ctx, []string{"gone"})
		if len(purge.Failed) != 1 {
			t.Fatalf("purge missing: %+v", purge.Failed)
		}
	})
}

func TestService_EmptyAllSaveSettingsAndReconcile(t *testing.T) { //nolint:cyclop
	t.Parallel()

	allure.Test(
		t,
		"empty all, save settings, recover lost rows from info.json, run cleaner",
		func(a *allure.Context) {
			t := a.T()
			root := t.TempDir()
			media, err := mediafs.New(root)
			if err != nil {
				t.Fatalf("media: %v", err)
			}
			err = os.MkdirAll(filepath.Join(root, "movies"), 0o750)
			if err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			err = os.WriteFile(filepath.Join(root, "movies", "a.mp4"), []byte("a"), 0o600)
			if err != nil {
				t.Fatalf("write a: %v", err)
			}
			err = os.WriteFile(filepath.Join(root, "movies", "b.mp4"), []byte("b"), 0o600)
			if err != nil {
				t.Fatalf("write b: %v", err)
			}

			store := newMemoryStore()
			settingsKV := &memoryKV{}
			svc := NewService(media, store, nil, settingsKV)
			cleaner := &recordingCleaner{}
			svc.SetCleaner(cleaner)
			ctx := context.Background()

			saved, err := svc.SaveSettings(ctx, Settings{RetentionDays: 7})
			if err != nil || saved.RetentionDays != 7 {
				t.Fatalf("save settings: %+v %v", saved, err)
			}
			loaded, err := svc.GetSettings(ctx)
			if err != nil || loaded.RetentionDays != 7 {
				t.Fatalf("get settings: %+v %v", loaded, err)
			}

			itemA, err := svc.Move(ctx, "movies/a.mp4", "user-1")
			if err != nil {
				t.Fatalf("move a: %v", err)
			}
			itemB, err := svc.Move(ctx, "movies/b.mp4", "")
			if err != nil {
				t.Fatalf("move b: %v", err)
			}
			if len(cleaner.softDeletes) != 2 {
				t.Fatalf("soft deletes: got %d want 2", len(cleaner.softDeletes))
			}

			store.mu.Lock()
			delete(store.items, itemB.ID)
			store.mu.Unlock()

			listed, err := svc.List(ctx)
			if err != nil || len(listed) != 2 {
				t.Fatalf("reconcile list: n=%d err=%v", len(listed), err)
			}

			n, err := svc.EmptyAll(ctx)
			if err != nil || n != 2 {
				t.Fatalf("empty: n=%d err=%v", n, err)
			}
			if cleaner.last.ID != itemA.ID && cleaner.last.ID != itemB.ID {
				t.Fatalf("cleaner last=%q", cleaner.last.ID)
			}

			listed, err = svc.List(ctx)
			if err != nil || len(listed) != 0 {
				t.Fatalf("after empty: n=%d err=%v", len(listed), err)
			}
		},
	)
}

func TestService_NilGuardsAndCorruptSettings(t *testing.T) {
	t.Parallel()

	allure.Test(t, "nil service and corrupt KV fall back safely", func(a *allure.Context) {
		t := a.T()
		ctx := context.Background()

		var svc *Service
		svc.SetCleaner(nil)
		prefixes, err := svc.OriginalPrefixes(ctx)
		if err != nil || prefixes != nil {
			t.Fatalf("nil prefixes: %v %v", prefixes, err)
		}
		_, err = svc.SaveSettings(ctx, Settings{})
		if err == nil {
			t.Fatal("expected settings unavailable")
		}

		settingsKV := &memoryKV{raw: []byte(`not-json`)}
		wired := NewService(nil, newMemoryStore(), nil, settingsKV)
		got, err := wired.GetSettings(ctx)
		want := DefaultSettings()
		if err != nil || got != want {
			t.Fatalf("corrupt kv: got %+v err=%v want %+v", got, err, want)
		}

		item := itemFromInfo(mediafs.TrashInfo{
			ID:              "11111111-1111-1111-1111-111111111111",
			OriginalRelPath: "movies/clip.mp4",
			TrashRelPath:    ".trash/11111111-1111-1111-1111-111111111111/movies/clip.mp4",
		})
		if item.DeletedAt.IsZero() {
			t.Fatal("expected deletedAt fallback")
		}
	})
}

func TestService_BrowseRestorePurgePaths(t *testing.T) {
	t.Parallel()

	allure.Test(t, "browse tree and bulk restore/purge paths drop exhausted item", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		media, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("media: %v", err)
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
		err = os.WriteFile(filepath.Join(dir, "S01", "e2.mkv"), []byte("ep2"), 0o600)
		if err != nil {
			t.Fatalf("write e2: %v", err)
		}
		err = os.WriteFile(filepath.Join(dir, "nfo.txt"), []byte("nfo"), 0o600)
		if err != nil {
			t.Fatalf("write nfo: %v", err)
		}

		store := newMemoryStore()
		svc := NewService(media, store, nil, nil)
		cleaner := &recordingCleaner{}
		svc.SetCleaner(cleaner)
		ctx := context.Background()

		item, err := svc.Move(ctx, "series/show", "user-1")
		if err != nil {
			t.Fatalf("move: %v", err)
		}

		tree, err := svc.Browse(ctx, item.ID, "")
		if err != nil || len(tree.Children) != 2 {
			t.Fatalf("browse: %+v err=%v", tree, err)
		}
		nested, err := svc.Browse(ctx, item.ID, "S01")
		if err != nil || len(nested.Children) != 2 {
			t.Fatalf("nested: %+v err=%v", nested, err)
		}

		_, err = svc.RestorePaths(ctx, item.ID, []string{"S01", "S01/e1.mkv"})
		if !errors.Is(err, ErrOverlappingPaths) {
			t.Fatalf("overlap: %v", err)
		}
		_, err = svc.RestorePaths(ctx, item.ID, nil)
		if !errors.Is(err, ErrPathsRequired) {
			t.Fatalf("required: %v", err)
		}

		restored, err := svc.RestorePaths(ctx, item.ID, []string{"nfo.txt", "S01/e1.mkv"})
		if err != nil || len(restored.OK) != 2 || len(restored.Failed) != 0 {
			t.Fatalf("restore paths: %+v err=%v", restored, err)
		}
		_, err = os.Stat(filepath.Join(root, "series", "show", "nfo.txt"))
		if err != nil {
			t.Fatalf("nfo: %v", err)
		}
		if len(cleaner.restores) < 2 {
			t.Fatalf("cleaner restores: %d", len(cleaner.restores))
		}

		purged, err := svc.PurgePaths(ctx, item.ID, []string{"S01/e2.mkv"})
		if err != nil || len(purged.OK) != 1 {
			t.Fatalf("purge: %+v err=%v", purged, err)
		}

		_, getErr := store.Get(ctx, item.ID)
		if !errors.Is(getErr, ErrNotFound) {
			t.Fatalf("expected row dropped, got %v", getErr)
		}
		_, err = os.Stat(filepath.Join(root, mediafs.TrashDirName, item.ID))
		if !os.IsNotExist(err) {
			t.Fatal("expected trash dir removed")
		}
	})
}
