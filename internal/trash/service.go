// Package trash implements the recycle-bin soft-delete flow.
package trash

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"path"
	"sort"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Service moves media into the trash root and restores or purges it.
type Service struct {
	media   *mediafs.Service
	store   Store
	access  *access.Service
	kv      SettingsKV
	cleaner Cleaner

	autoStop     chan struct{}
	autoOnce     sync.Once
	autoStopOnce sync.Once
}

// NewService constructs a recycle-bin service.
func NewService(
	media *mediafs.Service,
	store Store,
	accessService *access.Service,
	kv SettingsKV,
) *Service {
	return &Service{
		media:    media,
		store:    store,
		access:   accessService,
		kv:       kv,
		autoStop: make(chan struct{}),
	}
}

// SetCleaner wires metadata/cache cleanup used on permanent delete and purge.
func (s *Service) SetCleaner(cleaner Cleaner) {
	if s == nil {
		return
	}
	s.cleaner = cleaner
}

// Move relocates a media path into trash and records the item.
func (s *Service) Move(ctx context.Context, rawPath, deletedBy string) (Item, error) {
	if s == nil || s.media == nil || s.store == nil {
		return Item{}, ErrUnavailable
	}

	itemID, err := uuid.NewRandom()
	if err != nil {
		return Item{}, fmt.Errorf("trash id: %w", err)
	}

	originalRel, trashRel, err := s.media.MoveToTrash(rawPath, itemID.String())
	if err != nil {
		return Item{}, fmt.Errorf("move to trash: %w", err)
	}

	item := Item{
		ID:              itemID.String(),
		OriginalRelPath: originalRel,
		TrashRelPath:    trashRel,
		DeletedAt:       time.Now().UTC(),
		DeletedBy:       deletedBy,
	}
	s.attachLibrary(ctx, &item)

	info := mediafs.TrashInfo{
		ID:              item.ID,
		OriginalRelPath: item.OriginalRelPath,
		TrashRelPath:    item.TrashRelPath,
		LibraryID:       item.LibraryID,
		DeletedAt:       item.DeletedAt.Format(time.RFC3339Nano),
		DeletedBy:       item.DeletedBy,
	}
	err = s.media.WriteTrashInfo(item.ID, info)
	if err != nil {
		slog.Error("write trash info.json failed", "id", item.ID, "err", err)
	}

	err = s.store.Insert(ctx, item)
	if err != nil {
		_ = s.media.RestoreFromTrash(item.OriginalRelPath, item.TrashRelPath, item.ID)

		return Item{}, fmt.Errorf("insert trash item: %w", err)
	}

	if s.cleaner != nil {
		softErr := s.cleaner.OnSoftDelete(ctx, item)
		if softErr != nil {
			slog.Warn("trash soft-delete index update failed",
				slog.String("id", item.ID),
				slog.String("error", softErr.Error()),
			)
		}
	}

	slog.Info("media moved to trash",
		slog.String("action", "trash.move"),
		slog.String("id", item.ID),
		slog.String("path", item.OriginalRelPath),
	)

	return item, nil
}

// List returns recycle-bin items, recovering rows from info.json when needed.
func (s *Service) List(ctx context.Context) ([]Item, error) {
	if s == nil || s.store == nil {
		return nil, ErrUnavailable
	}

	s.reconcileDisk(ctx)

	items, err := s.store.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list trash: %w", err)
	}

	return items, nil
}

// Restore moves an item back to its original path.
func (s *Service) Restore(ctx context.Context, itemID string) (Item, error) {
	if s == nil || s.media == nil || s.store == nil {
		return Item{}, ErrUnavailable
	}

	item, err := s.store.Get(ctx, itemID)
	if err != nil {
		return Item{}, fmt.Errorf("get trash item: %w", err)
	}

	err = s.media.RestoreFromTrash(item.OriginalRelPath, item.TrashRelPath, item.ID)
	if err != nil {
		return Item{}, fmt.Errorf("restore from trash: %w", err)
	}

	err = s.store.Delete(ctx, item.ID)
	if err != nil {
		return Item{}, fmt.Errorf("delete trash row: %w", err)
	}

	if s.cleaner != nil {
		restoreErr := s.cleaner.OnRestore(ctx, item)
		if restoreErr != nil {
			slog.Warn("trash restore index update failed",
				slog.String("id", item.ID),
				slog.String("error", restoreErr.Error()),
			)
		}
	}

	slog.Info("media restored from trash",
		slog.String("action", "trash.restore"),
		slog.String("id", item.ID),
		slog.String("path", item.OriginalRelPath),
	)

	return item, nil
}

// DeleteForever removes the trash tree and runs cleaners for the original path.
func (s *Service) DeleteForever(ctx context.Context, itemID string) error {
	if s == nil || s.media == nil || s.store == nil {
		return ErrUnavailable
	}

	item, err := s.store.Get(ctx, itemID)
	if err != nil {
		return fmt.Errorf("get trash item: %w", err)
	}

	if s.cleaner != nil {
		cleanErr := s.cleaner.OnPermanentDelete(ctx, item)
		if cleanErr != nil {
			slog.Warn("trash permanent cleanup failed",
				slog.String("id", item.ID),
				slog.String("error", cleanErr.Error()),
			)
		}
	}

	err = s.media.RemoveTrashItem(item.ID)
	if err != nil {
		return fmt.Errorf("remove trash item: %w", err)
	}

	err = s.store.Delete(ctx, item.ID)
	if err != nil {
		return fmt.Errorf("delete trash row: %w", err)
	}

	slog.Info("trash item deleted forever",
		slog.String("action", "trash.delete_forever"),
		slog.String("id", item.ID),
		slog.String("path", item.OriginalRelPath),
	)

	return nil
}

// EmptyAll permanently deletes every trash item.
func (s *Service) EmptyAll(ctx context.Context) (int, error) {
	items, err := s.List(ctx)
	if err != nil {
		return 0, err
	}

	deleted := 0
	for _, item := range items {
		delErr := s.DeleteForever(ctx, item.ID)
		if delErr != nil {
			return deleted, delErr
		}
		deleted++
	}

	return deleted, nil
}

// Browse returns a shallow listing inside a trash item's payload tree.
func (s *Service) Browse(ctx context.Context, itemID, relInside string) (mediafs.TrashTreeResponse, error) {
	if s == nil || s.media == nil || s.store == nil {
		return mediafs.TrashTreeResponse{}, ErrUnavailable
	}

	item, err := s.store.Get(ctx, itemID)
	if err != nil {
		return mediafs.TrashTreeResponse{}, fmt.Errorf("get trash item: %w", err)
	}

	tree, err := s.media.ListTrashTree(item.ID, item.TrashRelPath, relInside)
	if err != nil {
		return mediafs.TrashTreeResponse{}, fmt.Errorf("browse trash tree: %w", err)
	}

	return tree, nil
}

// RestorePaths restores each relative path inside one trash item; failures are collected.
func (s *Service) RestorePaths(ctx context.Context, itemID string, paths []string) (PathBatchResult, error) {
	item, normalized, err := s.preparePathBatch(ctx, itemID, paths)
	if err != nil {
		return PathBatchResult{}, err
	}

	result := PathBatchResult{OK: make([]string, 0, len(normalized))}
	for _, rel := range normalized {
		restoreErr := s.restoreOnePath(ctx, item, rel)
		if restoreErr != nil {
			result.Failed = append(result.Failed, PathFailure{Path: rel, Err: restoreErr})

			continue
		}
		result.OK = append(result.OK, rel)
	}
	s.warnDropExhausted(ctx, item, "restore")

	return result, nil
}

// PurgePaths permanently deletes each relative path inside one trash item.
func (s *Service) PurgePaths(ctx context.Context, itemID string, paths []string) (PathBatchResult, error) {
	item, normalized, err := s.preparePathBatch(ctx, itemID, paths)
	if err != nil {
		return PathBatchResult{}, err
	}

	result := PathBatchResult{OK: make([]string, 0, len(normalized))}
	for _, rel := range normalized {
		purgeErr := s.purgeOnePath(ctx, item, rel)
		if purgeErr != nil {
			result.Failed = append(result.Failed, PathFailure{Path: rel, Err: purgeErr})

			continue
		}
		result.OK = append(result.OK, rel)
	}
	s.warnDropExhausted(ctx, item, "purge")

	return result, nil
}

// RestoreMany restores each id; failures are collected (partial success).
func (s *Service) RestoreMany(ctx context.Context, ids []string) BatchResult {
	return s.runMany(ids, func(itemID string) error {
		_, err := s.Restore(ctx, itemID)

		return err
	})
}

// DeleteForeverMany permanently deletes each id; failures are collected.
func (s *Service) DeleteForeverMany(ctx context.Context, ids []string) BatchResult {
	return s.runMany(ids, func(itemID string) error {
		return s.DeleteForever(ctx, itemID)
	})
}

// RestoreAll restores every trash item; failures are collected.
func (s *Service) RestoreAll(ctx context.Context) (BatchResult, error) {
	items, err := s.List(ctx)
	if err != nil {
		return BatchResult{}, err
	}

	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}

	return s.RestoreMany(ctx, ids), nil
}

// OriginalPrefixes returns original rel paths of trash items (indexer freeze).
func (s *Service) OriginalPrefixes(ctx context.Context) ([]string, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}

	prefixes, err := s.store.OriginalPrefixes(ctx)
	if err != nil {
		return nil, fmt.Errorf("list trash prefixes: %w", err)
	}

	return prefixes, nil
}

// PurgeExpired permanently deletes items older than deletedAt+retentionDays.
// No-op when recycle-bin retention is disabled.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	settings, err := s.GetSettings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, nil
	}

	items, err := s.List(ctx)
	if err != nil {
		return 0, err
	}

	now := time.Now().UTC()
	purged := 0
	for _, item := range items {
		expiresAt := item.DeletedAt.UTC().AddDate(0, 0, settings.RetentionDays)
		if now.Before(expiresAt) {
			continue
		}
		delErr := s.DeleteForever(ctx, item.ID)
		if delErr != nil {
			return purged, delErr
		}
		purged++
	}

	return purged, nil
}

// GetSettings returns recycle_bin KV or defaults.
func (s *Service) GetSettings(ctx context.Context) (Settings, error) {
	if s == nil || s.kv == nil {
		return DefaultSettings(), nil
	}

	raw, err := s.kv.GetSettingValue(ctx, settingsKey)
	if err != nil {
		//nolint:nilerr // missing row is the normal first-run case
		return DefaultSettings(), nil
	}

	var settings Settings
	err = json.Unmarshal(raw, &settings)
	if err != nil {
		//nolint:nilerr // corrupt value falls back to safe defaults
		return DefaultSettings(), nil
	}
	if settings.RetentionDays < 1 {
		settings.RetentionDays = defaultRetentionDays
	}

	return NormalizeSettings(settings)
}

// SaveSettings validates and upserts recycle_bin settings.
func (s *Service) SaveSettings(ctx context.Context, settings Settings) (Settings, error) {
	if s == nil || s.kv == nil {
		return Settings{}, ErrSettingsUnavailable
	}

	normalized, err := NormalizeSettings(settings)
	if err != nil {
		return Settings{}, err
	}

	raw, err := json.Marshal(normalized)
	if err != nil {
		return Settings{}, fmt.Errorf("encode trash settings: %w", err)
	}

	err = s.kv.SaveSettingValue(ctx, settingsKey, raw)
	if err != nil {
		return Settings{}, fmt.Errorf("save trash settings: %w", err)
	}

	return normalized, nil
}

// NormalizeSettings requires retentionDays in [1, maxRetentionDays].
func NormalizeSettings(settings Settings) (Settings, error) {
	if settings.RetentionDays < 1 || settings.RetentionDays > maxRetentionDays {
		return Settings{}, ErrInvalidRetention
	}

	return settings, nil
}

func (s *Service) preparePathBatch(
	ctx context.Context,
	itemID string,
	paths []string,
) (Item, []string, error) {
	if s == nil || s.media == nil || s.store == nil {
		return Item{}, nil, ErrUnavailable
	}

	normalized, err := normalizeBulkPaths(paths)
	if err != nil {
		return Item{}, nil, err
	}

	item, err := s.store.Get(ctx, itemID)
	if err != nil {
		return Item{}, nil, fmt.Errorf("get trash item: %w", err)
	}

	return item, normalized, nil
}

func (s *Service) restoreOnePath(ctx context.Context, item Item, rel string) error {
	err := s.media.RestoreTrashPath(item.ID, item.OriginalRelPath, item.TrashRelPath, rel)
	if err != nil {
		return fmt.Errorf("restore trash path: %w", err)
	}
	s.runPathCleaner(ctx, item, rel, true)
	slog.Info("media path restored from trash",
		slog.String("action", "trash.restore_path"),
		slog.String("id", item.ID),
		slog.String("path", path.Join(item.OriginalRelPath, rel)),
	)

	return nil
}

func (s *Service) purgeOnePath(ctx context.Context, item Item, rel string) error {
	s.runPathCleaner(ctx, item, rel, false)
	err := s.media.PurgeTrashPath(item.ID, item.TrashRelPath, rel)
	if err != nil {
		return fmt.Errorf("purge trash path: %w", err)
	}
	slog.Info("trash path deleted forever",
		slog.String("action", "trash.purge_path"),
		slog.String("id", item.ID),
		slog.String("path", path.Join(item.OriginalRelPath, rel)),
	)

	return nil
}

func (s *Service) runPathCleaner(ctx context.Context, item Item, rel string, restore bool) {
	if s.cleaner == nil {
		return
	}
	cleanItem := item
	cleanItem.OriginalRelPath = path.Join(item.OriginalRelPath, rel)
	cleanItem.TrashRelPath = path.Join(item.TrashRelPath, rel)
	var cleanErr error
	if restore {
		cleanErr = s.cleaner.OnRestore(ctx, cleanItem)
	} else {
		cleanErr = s.cleaner.OnPermanentDelete(ctx, cleanItem)
	}
	if cleanErr == nil {
		return
	}
	action := "purge"
	if restore {
		action = "restore"
	}
	slog.Warn("trash partial "+action+" index update failed",
		slog.String("id", item.ID),
		slog.String("path", rel),
		slog.String("error", cleanErr.Error()),
	)
}

func (s *Service) warnDropExhausted(ctx context.Context, item Item, action string) {
	dropErr := s.dropItemIfExhausted(ctx, item)
	if dropErr == nil {
		return
	}
	slog.Warn("trash drop after partial "+action+" failed",
		slog.String("id", item.ID),
		slog.String("error", dropErr.Error()),
	)
}

func (s *Service) dropItemIfExhausted(ctx context.Context, item Item) error {
	empty, err := s.media.TrashItemOnlyInfoLeft(item.ID)
	if err != nil {
		return fmt.Errorf("check exhausted trash item: %w", err)
	}
	if !empty {
		return nil
	}

	err = s.media.RemoveTrashItem(item.ID)
	if err != nil {
		return fmt.Errorf("remove exhausted trash item: %w", err)
	}
	err = s.store.Delete(ctx, item.ID)
	if err != nil {
		return fmt.Errorf("delete exhausted trash row: %w", err)
	}

	return nil
}

func normalizeBulkPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, ErrPathsRequired
	}
	if len(paths) > MaxBulkPaths {
		return nil, ErrTooManyPaths
	}

	out, err := dedupeCleanPaths(paths)
	if err != nil {
		return nil, err
	}
	if pathsOverlap(out) {
		return nil, ErrOverlappingPaths
	}

	return out, nil
}

func dedupeCleanPaths(paths []string) ([]string, error) {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, raw := range paths {
		clean, err := cleanBulkPath(raw)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[clean]; dup {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	if len(out) == 0 {
		return nil, ErrPathsRequired
	}
	sort.Strings(out)

	return out, nil
}

func cleanBulkPath(raw string) (string, error) {
	clean := path.Clean(strings.TrimPrefix(filepathToSlash(raw), "/"))
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", mediafs.ErrInvalidPath
	}

	return clean, nil
}

func pathsOverlap(paths []string) bool {
	for i := range paths {
		for j := i + 1; j < len(paths); j++ {
			if paths[j] == paths[i] || strings.HasPrefix(paths[j], paths[i]+"/") {
				return true
			}
		}
	}

	return false
}

func filepathToSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

func (s *Service) runMany(ids []string, apply func(itemID string) error) BatchResult {
	result := BatchResult{
		OK:     make([]string, 0, len(ids)),
		Failed: nil,
	}
	seen := make(map[string]struct{}, len(ids))
	for _, itemID := range ids {
		if itemID == "" {
			continue
		}
		if _, dup := seen[itemID]; dup {
			continue
		}
		seen[itemID] = struct{}{}

		err := apply(itemID)
		if err != nil {
			result.Failed = append(result.Failed, ItemFailure{ID: itemID, Err: err})

			continue
		}
		result.OK = append(result.OK, itemID)
	}

	return result
}

func (s *Service) attachLibrary(ctx context.Context, item *Item) {
	if s.access == nil {
		return
	}

	library, ok, lookupErr := s.access.LibraryForRelPath(ctx, item.OriginalRelPath)
	if lookupErr != nil {
		slog.Warn("trash library lookup failed", "path", item.OriginalRelPath, "err", lookupErr)

		return
	}
	if ok {
		item.LibraryID = library.ID
	}
}

func (s *Service) reconcileDisk(ctx context.Context) {
	if s.media == nil {
		return
	}

	ids, err := s.media.ListTrashItemIDs()
	if err != nil {
		slog.Warn("list trash dirs failed", "err", err)

		return
	}

	for _, itemID := range ids {
		_, getErr := s.store.Get(ctx, itemID)
		if getErr == nil {
			continue
		}
		info, readErr := s.media.ReadTrashInfo(itemID)
		if readErr != nil {
			continue
		}
		item := itemFromInfo(info)
		insErr := s.store.Insert(ctx, item)
		if insErr != nil {
			slog.Warn("recover trash row failed", "id", itemID, "err", insErr)
		}
	}
}

func itemFromInfo(info mediafs.TrashInfo) Item {
	item := Item{
		ID:              info.ID,
		OriginalRelPath: info.OriginalRelPath,
		TrashRelPath:    info.TrashRelPath,
		LibraryID:       info.LibraryID,
		DeletedBy:       info.DeletedBy,
	}
	if info.DeletedAt != "" {
		parsed, err := time.Parse(time.RFC3339Nano, info.DeletedAt)
		if err == nil {
			item.DeletedAt = parsed
		}
	}
	if item.DeletedAt.IsZero() {
		item.DeletedAt = time.Now().UTC()
	}

	return item
}
