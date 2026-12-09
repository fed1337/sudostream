package mediafs

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
)

const (
	// TrashDirName is the legacy media-root folder name and the test default trash leaf.
	TrashDirName = ".trash"
	// DefaultTrashRoot is the container recycle-bin path (bind-mount separately from /media).
	DefaultTrashRoot = "/trash"
	trashInfoName    = "info.json"
	dirPerm          = 0o750
	filePerm         = 0o600
)

var (
	// ErrTrashForbidden is returned when deleting the media root or a leftover media/.trash path.
	ErrTrashForbidden = errors.New("cannot delete trash or media root")
	// ErrRestoreConflict is returned when the original path already exists.
	ErrRestoreConflict = errors.New("restore destination exists")
	// ErrTrashItemMissing is returned when a trash item directory is gone.
	ErrTrashItemMissing = errors.New("trash item not found")
)

// TrashInfo is persisted beside a recycled tree so a lost DB row can be recovered.
type TrashInfo struct {
	ID              string `json:"id"`
	OriginalRelPath string `json:"originalRelPath"`
	TrashRelPath    string `json:"trashRelPath"`
	LibraryID       string `json:"libraryId,omitempty"`
	DeletedAt       string `json:"deletedAt"`
	DeletedBy       string `json:"deletedBy,omitempty"`
}

// MoveToTrash relocates a file or directory under trashRoot/<itemID>/<original rel path>.
func (s *Service) MoveToTrash(rawPath, itemID string) (string, string, error) {
	err := validateTrashItemID(itemID)
	if err != nil {
		return "", "", err
	}

	fullPath, relPath, err := s.resolve(rawPath)
	if err != nil {
		return "", "", err
	}
	if relPath == "" || isMediaDotTrashRel(relPath) {
		return "", "", ErrTrashForbidden
	}

	_, err = os.Stat(fullPath)
	if err != nil {
		return "", "", fmt.Errorf("stat trash source: %w", err)
	}

	trashRel := path.Join(itemID, relPath)
	destFull, err := s.resolveTrashAbs(trashRel)
	if err != nil {
		return "", "", err
	}

	err = os.MkdirAll(filepath.Dir(destFull), dirPerm)
	if err != nil {
		return "", "", fmt.Errorf("create trash parent: %w", err)
	}

	err = os.Rename(fullPath, destFull)
	if err != nil {
		return "", "", deleteError(relPath, err)
	}

	return relPath, trashRel, nil
}

// RestoreFromTrash moves a trash tree back to originalRel. Collision returns ErrRestoreConflict.
func (s *Service) RestoreFromTrash(originalRel, trashRel, itemID string) error {
	err := validateTrashItemID(itemID)
	if err != nil {
		return err
	}

	originalRel = filepath.ToSlash(strings.TrimPrefix(originalRel, "/"))
	if originalRel == "" || isMediaDotTrashRel(originalRel) || !isTrashRelPath(trashRel) {
		return ErrInvalidPath
	}

	srcFull, destFull, err := s.resolveRestorePaths(originalRel, trashRel)
	if err != nil {
		return err
	}

	err = os.MkdirAll(filepath.Dir(destFull), dirPerm)
	if err != nil {
		return fmt.Errorf("create restore parent: %w", err)
	}

	err = os.Rename(srcFull, destFull)
	if err != nil {
		return deleteError(originalRel, err)
	}

	return s.RemoveTrashItem(itemID)
}

func (s *Service) resolveRestorePaths(originalRel, trashRel string) (string, string, error) {
	srcFull, err := s.resolveTrashAbs(trashRel)
	if err != nil {
		return "", "", err
	}
	_, err = os.Stat(srcFull)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", ErrTrashItemMissing
		}

		return "", "", fmt.Errorf("stat trash item: %w", err)
	}

	destFull, _, err := s.resolve(originalRel)
	if err != nil {
		return "", "", err
	}
	_, err = os.Stat(destFull)
	if err == nil {
		return "", "", ErrRestoreConflict
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("stat restore destination: %w", err)
	}

	return srcFull, destFull, nil
}

// RemoveTrashItem deletes trashRoot/<itemID> including info.json.
func (s *Service) RemoveTrashItem(itemID string) error {
	err := validateTrashItemID(itemID)
	if err != nil {
		return err
	}

	fullPath, err := s.resolveTrashAbs(itemID)
	if err != nil {
		return err
	}

	err = os.RemoveAll(fullPath)
	if err != nil {
		return fmt.Errorf("remove trash item: %w", err)
	}

	return nil
}

// WriteTrashInfo stores info.json under trashRoot/<itemID>/.
func (s *Service) WriteTrashInfo(itemID string, info TrashInfo) error {
	err := validateTrashItemID(itemID)
	if err != nil {
		return err
	}

	dirFull, err := s.resolveTrashAbs(itemID)
	if err != nil {
		return err
	}
	err = os.MkdirAll(dirFull, dirPerm)
	if err != nil {
		return fmt.Errorf("create trash item dir: %w", err)
	}

	payload, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("encode trash info: %w", err)
	}

	infoPath := filepath.Join(dirFull, trashInfoName)
	// #nosec G304 -- infoPath is under trash root after resolveTrashAbs
	err = os.WriteFile(infoPath, payload, filePerm)
	if err != nil {
		return fmt.Errorf("write trash info: %w", err)
	}

	return nil
}

// ReadTrashInfo loads info.json for a trash item.
func (s *Service) ReadTrashInfo(itemID string) (TrashInfo, error) {
	err := validateTrashItemID(itemID)
	if err != nil {
		return TrashInfo{}, err
	}

	dirFull, err := s.resolveTrashAbs(itemID)
	if err != nil {
		return TrashInfo{}, err
	}

	infoPath := filepath.Join(dirFull, trashInfoName)
	// #nosec G304 -- infoPath is under trash root after resolveTrashAbs
	payload, err := os.ReadFile(infoPath)
	if err != nil {
		return TrashInfo{}, fmt.Errorf("read trash info: %w", err)
	}

	var info TrashInfo
	err = json.Unmarshal(payload, &info)
	if err != nil {
		return TrashInfo{}, fmt.Errorf("decode trash info: %w", err)
	}

	return info, nil
}

// ListTrashItemIDs returns UUID directory names under the trash root.
func (s *Service) ListTrashItemIDs() ([]string, error) {
	entries, err := os.ReadDir(s.trashRoot)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}

		return nil, fmt.Errorf("read trash dir: %w", err)
	}

	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if validateTrashItemID(entry.Name()) != nil {
			continue
		}
		ids = append(ids, entry.Name())
	}

	return ids, nil
}

// TrashFilePath resolves a stored trashRelPath to an absolute file path under trashRoot.
func (s *Service) TrashFilePath(trashRel string) (string, error) {
	fullPath, err := s.resolveTrashAbs(trashRel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return "", fmt.Errorf("stat trash file path: %w", err)
	}
	if info.IsDir() {
		return "", fs.ErrInvalid
	}

	return fullPath, nil
}

// TrashDirPath resolves a stored trashRelPath to an absolute directory under trashRoot.
func (s *Service) TrashDirPath(trashRel string) (string, error) {
	fullPath, err := s.resolveTrashAbs(trashRel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(fullPath)
	if err != nil {
		return "", fmt.Errorf("stat trash directory path: %w", err)
	}
	if !info.IsDir() {
		return "", fs.ErrInvalid
	}

	return fullPath, nil
}

// isMediaDotTrashRel forbids operating on a leftover .trash tree under the media root.
func isMediaDotTrashRel(relPath string) bool {
	relPath = filepath.ToSlash(strings.TrimPrefix(relPath, "/"))

	return relPath == TrashDirName || strings.HasPrefix(relPath, TrashDirName+"/")
}

// isTrashRelPath reports whether rel is a recycle-bin store path (itemID/... or legacy .trash/...).
func isTrashRelPath(relPath string) bool {
	_, err := trashStoreRel(relPath)

	return err == nil
}

// trashStoreRel normalizes DB/API trash paths to itemID[/...] under trashRoot.
func trashStoreRel(trashRel string) (string, error) {
	rel := filepath.ToSlash(strings.TrimPrefix(strings.TrimSpace(trashRel), "/"))
	if rel == "" || strings.Contains(rel, "\x00") {
		return "", ErrInvalidPath
	}
	if rel == TrashDirName {
		return "", ErrInvalidPath
	}
	if after, ok := strings.CutPrefix(rel, TrashDirName+"/"); ok {
		rel = after
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", ErrInvalidPath
	}
	itemID, _, _ := strings.Cut(clean, "/")
	if validateTrashItemID(itemID) != nil {
		return "", ErrInvalidPath
	}

	return clean, nil
}

func (s *Service) resolveTrashAbs(trashRel string) (string, error) {
	storeRel, err := trashStoreRel(trashRel)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(s.trashRoot, filepath.FromSlash(storeRel))
	absCandidate, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("abs trash candidate: %w", err)
	}
	if !isWithinRoot(s.trashRoot, absCandidate) {
		return "", ErrPathOutsideRoot
	}
	resolved := absCandidate
	target, evalErr := filepath.EvalSymlinks(absCandidate)
	if evalErr == nil {
		resolved = target
	} else if !errors.Is(evalErr, os.ErrNotExist) {
		return "", fmt.Errorf("resolve trash candidate symlinks: %w", evalErr)
	}
	if !isWithinRoot(s.trashRoot, resolved) {
		return "", ErrPathOutsideRoot
	}

	return resolved, nil
}

func validateTrashItemID(itemID string) error {
	_, err := uuid.Parse(itemID)
	if err != nil {
		return ErrInvalidPath
	}

	return nil
}

// TrashTreeEntry is one direct child under a deleted item's tree.
type TrashTreeEntry struct {
	Name    string `json:"name"`
	RelPath string `json:"relPath"`
	IsDir   bool   `json:"isDir"`
	Size    int64  `json:"size"`
}

// TrashTreeResponse is a shallow listing inside one trash item payload.
type TrashTreeResponse struct {
	Path     string           `json:"path"`
	IsDir    bool             `json:"isDir"`
	Children []TrashTreeEntry `json:"children"`
}

// ListTrashTree lists direct children under trashRelRoot/relInside (relInside may be empty).
// When the payload is a file, returns IsDir=false and empty children.
func (s *Service) ListTrashTree(itemID, trashRelRoot, relInside string) (TrashTreeResponse, error) {
	inside, fullPath, err := s.prepareTrashInside(itemID, trashRelRoot, relInside, false)
	if err != nil {
		return TrashTreeResponse{}, err
	}

	info, err := statTrashPath(fullPath, "stat trash tree")
	if err != nil {
		return TrashTreeResponse{}, err
	}

	resp := TrashTreeResponse{
		Path:     inside,
		IsDir:    info.IsDir(),
		Children: []TrashTreeEntry{},
	}
	if !info.IsDir() {
		return resp, nil
	}

	children, err := listTrashTreeChildren(fullPath, inside)
	if err != nil {
		return TrashTreeResponse{}, err
	}
	resp.Children = children

	return resp, nil
}

// RestoreTrashPath moves one file/subdir from a trash item back under originalRelRoot.
func (s *Service) RestoreTrashPath(itemID, originalRelRoot, trashRelRoot, relInside string) error {
	inside, srcFull, err := s.prepareTrashInside(itemID, trashRelRoot, relInside, true)
	if err != nil {
		return err
	}

	originalRelRoot = filepath.ToSlash(strings.TrimPrefix(originalRelRoot, "/"))
	trashRelRoot = filepath.ToSlash(strings.TrimPrefix(trashRelRoot, "/"))
	if originalRelRoot == "" || isMediaDotTrashRel(originalRelRoot) || !isTrashRelPath(trashRelRoot) {
		return ErrInvalidPath
	}

	_, err = statTrashPath(srcFull, "stat trash path")
	if err != nil {
		return err
	}

	destRel := path.Join(originalRelRoot, inside)
	destFull, _, err := s.resolve(destRel)
	if err != nil {
		return err
	}
	err = assertRestoreDestinationFree(destFull)
	if err != nil {
		return err
	}

	err = os.MkdirAll(filepath.Dir(destFull), dirPerm)
	if err != nil {
		return fmt.Errorf("create restore parent: %w", err)
	}

	err = os.Rename(srcFull, destFull)
	if err != nil {
		return deleteError(destRel, err)
	}

	_ = s.pruneEmptyTrashParents(itemID, trashRelRoot, path.Dir(inside))

	return nil
}

// PurgeTrashPath permanently deletes one file/subdir inside a trash item.
func (s *Service) PurgeTrashPath(itemID, trashRelRoot, relInside string) error {
	inside, fullPath, err := s.prepareTrashInside(itemID, trashRelRoot, relInside, true)
	if err != nil {
		return err
	}

	trashRelRoot = filepath.ToSlash(strings.TrimPrefix(trashRelRoot, "/"))
	if !isTrashRelPath(trashRelRoot) {
		return ErrInvalidPath
	}

	_, err = statTrashPath(fullPath, "stat trash purge path")
	if err != nil {
		return err
	}

	err = os.RemoveAll(fullPath)
	if err != nil {
		return fmt.Errorf("purge trash path: %w", err)
	}

	_ = s.pruneEmptyTrashParents(itemID, trashRelRoot, path.Dir(inside))

	return nil
}

// TrashItemOnlyInfoLeft reports whether trashRoot/<id> has no payload left (only info.json or empty).
func (s *Service) TrashItemOnlyInfoLeft(itemID string) (bool, error) {
	err := validateTrashItemID(itemID)
	if err != nil {
		return false, err
	}

	dirFull, err := s.resolveTrashAbs(itemID)
	if err != nil {
		return false, err
	}

	entries, err := os.ReadDir(dirFull)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}

		return false, fmt.Errorf("read trash item dir: %w", err)
	}

	for _, entry := range entries {
		if entry.Name() == trashInfoName {
			continue
		}

		return false, nil
	}

	return true, nil
}

func (s *Service) prepareTrashInside(
	itemID, trashRelRoot, relInside string,
	requireInside bool,
) (string, string, error) {
	err := validateTrashItemID(itemID)
	if err != nil {
		return "", "", err
	}

	inside, err := normalizeTrashInside(relInside)
	if err != nil {
		return "", "", err
	}
	if requireInside && inside == "" {
		return "", "", ErrInvalidPath
	}

	fullPath, err := s.resolveTrashChild(itemID, trashRelRoot, inside)
	if err != nil {
		return "", "", err
	}

	return inside, fullPath, nil
}

func (s *Service) resolveTrashChild(itemID, trashRelRoot, inside string) (string, error) {
	payloadRoot, err := trashStoreRel(trashRelRoot)
	if err != nil {
		return "", err
	}
	wantPrefix := itemID
	if payloadRoot != wantPrefix && !strings.HasPrefix(payloadRoot, wantPrefix+"/") {
		return "", ErrInvalidPath
	}

	childRel := payloadRoot
	if inside != "" {
		childRel = path.Join(payloadRoot, inside)
	}

	return s.resolveTrashAbs(childRel)
}

func (s *Service) pruneEmptyTrashParents(itemID, trashRelRoot, startInside string) error {
	payloadRoot, err := trashStoreRel(trashRelRoot)
	if err != nil {
		return err
	}
	err = s.pruneEmptyInsideChain(itemID, payloadRoot, startInside)
	if err != nil {
		return err
	}
	if payloadRoot == itemID {
		return nil
	}

	return s.pruneEmptyPayloadAncestors(itemID, payloadRoot)
}

func (s *Service) pruneEmptyInsideChain(itemID, payloadRoot, startInside string) error {
	cur := filepath.ToSlash(strings.Trim(startInside, "/"))
	for cur != "" && cur != "." {
		full, err := s.resolveTrashChild(itemID, payloadRoot, cur)
		if err != nil {
			return err
		}
		empty, exists, err := dirEmptyOrMissing(full)
		if err != nil {
			return err
		}
		if !exists {
			cur = parentRelPath(cur)

			continue
		}
		if !empty {
			return nil
		}
		err = os.Remove(full)
		if err != nil {
			return fmt.Errorf("remove empty trash parent: %w", err)
		}
		cur = parentRelPath(cur)
	}

	return nil
}

func (s *Service) pruneEmptyPayloadAncestors(wantPrefix, payloadRoot string) error {
	full, err := s.resolveTrashAbs(payloadRoot)
	if err != nil {
		return err
	}
	empty, exists, err := dirEmptyOrMissing(full)
	if err != nil {
		return err
	}
	if !exists || !empty {
		return nil
	}
	_ = os.Remove(full)

	parentRel := path.Dir(payloadRoot)
	for parentRel != wantPrefix && strings.HasPrefix(parentRel, wantPrefix+"/") {
		removed, pruneErr := s.removeIfEmptyTrashDir(parentRel)
		if pruneErr != nil || !removed {
			return pruneErr
		}
		next := path.Dir(parentRel)
		if next == parentRel {
			break
		}
		parentRel = next
	}

	return nil
}

func (s *Service) removeIfEmptyTrashDir(relPath string) (bool, error) {
	full, err := s.resolveTrashAbs(relPath)
	if err != nil {
		return false, err
	}
	empty, exists, err := dirEmptyOrMissing(full)
	if err != nil || !exists || !empty {
		return false, err
	}
	err = os.Remove(full)
	if err != nil {
		return false, fmt.Errorf("remove empty trash ancestor: %w", err)
	}

	return true, nil
}

func listTrashTreeChildren(fullPath, inside string) ([]TrashTreeEntry, error) {
	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, fmt.Errorf("read trash tree: %w", err)
	}

	children := make([]TrashTreeEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if name == trashInfoName || strings.HasPrefix(name, ".") {
			continue
		}
		entryInfo, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}
		children = append(children, TrashTreeEntry{
			Name:    name,
			RelPath: path.Join(inside, name),
			IsDir:   entry.IsDir(),
			Size:    sizeOf(entryInfo),
		})
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].IsDir != children[j].IsDir {
			return children[i].IsDir
		}

		return strings.ToLower(children[i].Name) < strings.ToLower(children[j].Name)
	})

	return children, nil
}

func statTrashPath(fullPath, op string) (os.FileInfo, error) {
	info, err := os.Stat(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrTrashItemMissing
		}

		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return info, nil
}

func assertRestoreDestinationFree(destFull string) error {
	_, err := os.Stat(destFull)
	if err == nil {
		return ErrRestoreConflict
	}
	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat restore destination: %w", err)
	}

	return nil
}

func dirEmptyOrMissing(fullPath string) (bool, bool, error) {
	entries, readErr := os.ReadDir(fullPath)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			return false, false, nil
		}

		return false, false, fmt.Errorf("read trash dir: %w", readErr)
	}

	return len(entries) == 0, true, nil
}

func parentRelPath(cur string) string {
	parent := path.Dir(cur)
	if parent == cur || parent == "." {
		return ""
	}

	return parent
}

func normalizeTrashInside(relInside string) (string, error) {
	relInside = filepath.ToSlash(strings.TrimSpace(strings.TrimPrefix(relInside, "/")))
	if relInside == "" || relInside == "." {
		return "", nil
	}
	if strings.Contains(relInside, "\x00") {
		return "", ErrInvalidPath
	}
	clean := path.Clean(relInside)
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") {
		return "", ErrInvalidPath
	}
	if clean == "." {
		return "", nil
	}
	if path.IsAbs(clean) || strings.HasPrefix(clean, "/") {
		return "", ErrInvalidPath
	}

	return clean, nil
}
