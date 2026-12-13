package metadata

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
	"sudoStream/internal/mediahash"
	"sudoStream/internal/observability"
	"sync"
	"time"
)

// IndexStore persists probed metadata rows.
type IndexStore interface {
	Get(ctx context.Context, libraryID, relPath string) (Row, error)
	UpsertOriginal(
		ctx context.Context,
		libraryID, relPath string,
		original VideoFields,
		fileMtime time.Time,
		fileSize int64,
		probedAt time.Time,
	) error
	ListIndexedPaths(ctx context.Context, libraryID string) ([]string, error)
	DeletePath(ctx context.Context, libraryID, relPath string) error
	NeedsProbe(
		ctx context.Context,
		libraryID, relPath string,
		fileMtime time.Time,
		fileSize int64,
	) (bool, error)
}

// Indexer walks libraries and caches ffprobe results.
type Indexer struct {
	media        *mediafs.Service
	store        IndexStore
	frozen       FrozenPaths
	pathCleaners []PathStateCleaner
	probe        func(ctx context.Context, absPath string) (VideoFields, error)
	stopCh       chan struct{}
	stopOnce     sync.Once
	wg           sync.WaitGroup
}

// FrozenPaths lists original rel paths sitting in the recycle bin.
type FrozenPaths interface {
	OriginalPrefixes(ctx context.Context) ([]string, error)
}

// PathStateCleaner removes per-user flags (watch / favorite) when indexed media
// disappears from disk during metadata.scan stale prune.
type PathStateCleaner interface {
	DeleteForLibraryPath(ctx context.Context, libraryID, relPath string) error
	// DeleteOrphansForLibrary removes flag rows with no matching media_metadata row
	// (leftovers from older scans before path cleaners, or any out-of-band metadata delete).
	DeleteOrphansForLibrary(ctx context.Context, libraryID string) error
}

// NewIndexer constructs a metadata indexer.
func NewIndexer(media *mediafs.Service, store IndexStore) *Indexer {
	return &Indexer{
		media:  media,
		store:  store,
		stopCh: make(chan struct{}),
	}
}

// SetFrozenPaths skips recycle-bin originals during stale-row prune.
func (i *Indexer) SetFrozenPaths(frozen FrozenPaths) {
	if i == nil {
		return
	}
	i.frozen = frozen
}

// SetPathStateCleaners registers watch/favorite (etc.) cleaners for stale-path prune.
func (i *Indexer) SetPathStateCleaners(cleaners ...PathStateCleaner) {
	if i == nil {
		return
	}
	i.pathCleaners = append([]PathStateCleaner(nil), cleaners...)
}

// Shutdown cancels in-flight indexing work and waits for background goroutines.
func (i *Indexer) Shutdown() {
	if i == nil || i.stopCh == nil {
		return
	}

	i.stopOnce.Do(func() {
		close(i.stopCh)
	})
	i.wg.Wait()
}

// IndexLibraryAsync probes changed video files for one library in the background.
func (i *Indexer) IndexLibraryAsync(_ context.Context, library access.Library) {
	if i == nil || i.media == nil || i.store == nil || library.ID == "" {
		return
	}

	select {
	case <-i.stopCh:
		return
	default:
	}

	//nolint:contextcheck // background indexing uses service-owned shutdown context
	i.wg.Go(func() {
		ctx, cancel := i.backgroundContext()
		defer cancel()
		i.indexLibrary(ctx, library)
	})
}

// IndexLibrariesAsync probes changed video files for each library in the background.
func (i *Indexer) IndexLibrariesAsync(_ context.Context, libraries []access.Library) {
	if i == nil || i.media == nil || i.store == nil || len(libraries) == 0 {
		return
	}

	select {
	case <-i.stopCh:
		return
	default:
	}

	//nolint:contextcheck // background indexing uses service-owned shutdown context
	i.wg.Go(func() {
		ctx, cancel := i.backgroundContext()
		defer cancel()

		for _, library := range libraries {
			if ctx.Err() != nil {
				return
			}

			i.indexLibrary(ctx, library)
		}
	})
}

// IndexLibrary probes changed video files for one library and returns files indexed.
func (i *Indexer) IndexLibrary(ctx context.Context, library access.Library) (int, error) {
	if i == nil || i.media == nil || i.store == nil || library.ID == "" {
		return 0, nil
	}

	if ctx.Err() != nil {
		return 0, fmt.Errorf("index library canceled: %w", ctx.Err())
	}

	count := i.indexLibrary(ctx, library)
	err := ctx.Err()
	if err != nil {
		return count, fmt.Errorf("index library canceled: %w", err)
	}

	return count, nil
}

func (i *Indexer) backgroundContext() (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		select {
		case <-i.stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()

	return ctx, cancel
}

func (i *Indexer) indexLibrary(
	ctx context.Context,
	library access.Library,
) int {
	roots := library.RootPaths()
	if len(roots) == 0 {
		return 0
	}

	indexed := make(map[string]struct{})
	var filesIndexed int

	for _, root := range roots {
		count := i.indexRoot(ctx, library, root, indexed)
		filesIndexed += count
	}

	i.deleteStalePaths(ctx, library, indexed)

	slog.Info("metadata index completed",
		slog.String("action", "metadata.index"),
		slog.String("library_id", library.ID),
		slog.String("library_slug", library.Slug),
		slog.Int("files_indexed", filesIndexed),
	)

	return filesIndexed
}

func (i *Indexer) indexRoot( //nolint:cyclop,funlen // walk callback
	ctx context.Context,
	library access.Library,
	root string,
	indexed map[string]struct{},
) int {
	rootPath, err := i.media.DirPath(root)
	if err != nil {
		slog.Warn("metadata index skipped library root",
			slog.String("action", "metadata.index"),
			slog.String("library_id", library.ID),
			slog.String("library_slug", library.Slug),
			slog.String("root", root),
			slog.String("error", err.Error()),
		)

		return 0
	}

	var filesIndexed int

	walkErr := filepath.WalkDir(rootPath, func(absPath string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err != nil {
			return err
		}

		if entry.IsDir() {
			if strings.HasPrefix(entry.Name(), ".") && absPath != rootPath {
				return filepath.SkipDir
			}

			return nil
		}

		if !IsVideoExtension(filepath.Ext(entry.Name())) {
			return nil
		}

		relPath, err := i.relPathFor(absPath)
		if err != nil {
			slog.Warn("metadata index skipped file",
				slog.String("action", "metadata.index"),
				slog.String("library_id", library.ID),
				slog.String("path", absPath),
				slog.String("error", err.Error()),
			)

			return nil
		}

		indexed[relPath] = struct{}{}

		info, err := entry.Info()
		if err != nil {
			return nil //nolint:nilerr // skip unreadable files during indexing
		}

		needsProbe, err := i.store.NeedsProbe(ctx, library.ID, relPath, info.ModTime(), info.Size())
		if err != nil {
			slog.Warn("metadata index probe check failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", library.ID),
				slog.String("path", relPath),
				slog.String("error", err.Error()),
			)

			return nil
		}

		if !needsProbe {
			return nil
		}

		start := time.Now()
		fields, err := i.probeFile(ctx, absPath)
		status := "success"
		if err != nil {
			status = "error"
			observability.RecordMetadataProbe(status, time.Since(start))
			slog.Warn("metadata probe failed",
				slog.String("action", "metadata.probe"),
				slog.String("library_id", library.ID),
				slog.String("path", relPath),
				slog.String("error", err.Error()),
			)

			return nil
		}

		observability.RecordMetadataProbe(status, time.Since(start))

		var existingOriginal VideoFields
		existing, getErr := i.store.Get(ctx, library.ID, relPath)
		switch {
		case getErr == nil:
			existingOriginal = existing.Original
		case errors.Is(getErr, ErrNotFound):
			// first index
		default:
			slog.Warn("metadata index load existing failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", library.ID),
				slog.String("path", relPath),
				slog.String("error", getErr.Error()),
			)
		}

		fields = attachIdentityHashes(ctx, absPath, fields, existingOriginal)
		fields = placeMKVLevel70(library.Type, fields)

		err = i.store.UpsertOriginal(
			ctx,
			library.ID,
			relPath,
			fields,
			info.ModTime(),
			info.Size(),
			time.Now().UTC(),
		)
		if err != nil {
			slog.Warn("metadata index upsert failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", library.ID),
				slog.String("path", relPath),
				slog.String("error", err.Error()),
			)

			return nil
		}

		filesIndexed++
		observability.RecordMetadataIndexFile(library.Slug)

		return nil
	})
	if walkErr != nil {
		slog.Warn("metadata index walk failed",
			slog.String("action", "metadata.index"),
			slog.String("library_id", library.ID),
			slog.String("library_slug", library.Slug),
			slog.String("root", root),
			slog.String("error", walkErr.Error()),
		)
	}

	return filesIndexed
}

func (i *Indexer) probeFile(ctx context.Context, absPath string) (VideoFields, error) {
	if i.probe != nil {
		return i.probe(ctx, absPath)
	}

	return ProbePathContext(ctx, absPath)
}

// attachIdentityHashes merges scan-time content hashes onto probed fields.
// Existing MovieHash / Ed2kHash values are never recomputed or overwritten.
func attachIdentityHashes(
	ctx context.Context,
	absPath string,
	fields VideoFields,
	existingOriginal VideoFields,
) VideoFields {
	out := fields
	attachMovieHash(absPath, &out, existingOriginal)
	attachEd2kHash(ctx, absPath, &out, existingOriginal)

	return out
}

func attachMovieHash(absPath string, out *VideoFields, existing VideoFields) {
	if stringPtrSet(existing.MovieHash) {
		out.MovieHash = existing.MovieHash
		if existing.HashFileSize != nil {
			out.HashFileSize = existing.HashFileSize
		}

		return
	}

	hash, size, err := mediahash.MovieHash(absPath)
	switch {
	case err == nil:
		out.MovieHash = &hash
		setHashFileSizeIfNil(out, size)
	case errors.Is(err, mediahash.ErrFileTooSmall):
		// leave unset — file under OpenSubtitles minimum size
	default:
		slog.Debug("moviehash failed",
			slog.String("action", "metadata.hash"),
			slog.String("path", absPath),
			slog.String("error", err.Error()),
		)
	}
}

func attachEd2kHash(ctx context.Context, absPath string, out *VideoFields, existing VideoFields) {
	if stringPtrSet(existing.Ed2kHash) {
		out.Ed2kHash = existing.Ed2kHash
		if out.HashFileSize == nil && existing.HashFileSize != nil {
			out.HashFileSize = existing.HashFileSize
		}

		return
	}

	slog.Debug("ed2k hash start",
		slog.String("action", "metadata.hash"),
		slog.String("path", absPath),
	)
	hash, size, err := mediahash.Ed2kContext(ctx, absPath)
	if err != nil {
		slog.Debug("ed2k hash failed",
			slog.String("action", "metadata.hash"),
			slog.String("path", absPath),
			slog.String("error", err.Error()),
		)

		return
	}

	out.Ed2kHash = &hash
	setHashFileSizeIfNil(out, size)
	slog.Debug("ed2k hash done",
		slog.String("action", "metadata.hash"),
		slog.String("path", absPath),
	)
}

func setHashFileSizeIfNil(fields *VideoFields, size int64) {
	if fields.HashFileSize == nil {
		fields.HashFileSize = &size
	}
}

func stringPtrSet(value *string) bool {
	return value != nil && *value != ""
}

// IdentityHashesIncomplete reports whether scan-time hashes still need backfill.
// MovieHash is only required when the file is large enough for OpenSubtitles moviehash.
func IdentityHashesIncomplete(fields VideoFields, fileSize int64) bool {
	if !stringPtrSet(fields.Ed2kHash) {
		return true
	}
	if fileSize >= mediahash.MovieHashMinSize && !stringPtrSet(fields.MovieHash) {
		return true
	}

	return false
}

func (i *Indexer) deleteStalePaths(
	ctx context.Context,
	library access.Library,
	indexed map[string]struct{},
) {
	paths, err := i.store.ListIndexedPaths(ctx, library.ID)
	if err != nil {
		slog.Warn("metadata index list stale failed",
			slog.String("action", "metadata.index"),
			slog.String("library_id", library.ID),
			slog.String("error", err.Error()),
		)

		return
	}

	var frozen []string
	if i.frozen != nil {
		frozen, err = i.frozen.OriginalPrefixes(ctx)
		if err != nil {
			slog.Warn("metadata index list trash prefixes failed",
				slog.String("action", "metadata.index"),
				slog.String("error", err.Error()),
			)
		}
	}

	for _, relPath := range paths {
		if _, ok := indexed[relPath]; ok {
			continue
		}
		if frozenPath(relPath, frozen) {
			continue
		}

		err = i.store.DeletePath(ctx, library.ID, relPath)
		if err != nil {
			slog.Warn("metadata index delete stale failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", library.ID),
				slog.String("path", relPath),
				slog.String("error", err.Error()),
			)

			continue
		}

		i.cleanPathState(ctx, library.ID, relPath)
	}

	i.cleanOrphanPathState(ctx, library.ID)
}

func (i *Indexer) cleanPathState(ctx context.Context, libraryID, relPath string) {
	for _, cleaner := range i.pathCleaners {
		if cleaner == nil {
			continue
		}
		cleanErr := cleaner.DeleteForLibraryPath(ctx, libraryID, relPath)
		if cleanErr != nil {
			slog.Warn("metadata index path state cleanup failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", libraryID),
				slog.String("path", relPath),
				slog.String("error", cleanErr.Error()),
			)
		}
	}
}

func (i *Indexer) cleanOrphanPathState(ctx context.Context, libraryID string) {
	for _, cleaner := range i.pathCleaners {
		if cleaner == nil {
			continue
		}
		cleanErr := cleaner.DeleteOrphansForLibrary(ctx, libraryID)
		if cleanErr != nil {
			slog.Warn("metadata index orphan path state cleanup failed",
				slog.String("action", "metadata.index"),
				slog.String("library_id", libraryID),
				slog.String("error", cleanErr.Error()),
			)
		}
	}
}

func (i *Indexer) relPathFor(absPath string) (string, error) {
	mediaRoot := i.media.Root()
	rel, err := filepath.Rel(mediaRoot, absPath)
	if err != nil {
		return "", fmt.Errorf("rel path: %w", err)
	}

	return filepath.ToSlash(rel), nil
}

func frozenPath(relPath string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if access.PathWithinRoot(relPath, prefix) {
			return true
		}
	}

	return false
}

// LibraryCatalog lists registered libraries for metadata resolution.
type LibraryCatalog interface {
	ListLibraries(ctx context.Context) ([]access.Library, error)
}

// Service coordinates metadata reads and writes.
type Service struct {
	media     *mediafs.Service
	access    LibraryCatalog
	store     Repository
	indexer   *Indexer
	writeTags func(ctx context.Context, absPath string, tags map[string]string) error
	probe     func(ctx context.Context, absPath string) (VideoFields, error)
	policy    WritePolicySource
	jobs      JobRunner
}

// Repository persists metadata rows for the domain service.
type Repository interface {
	Get(ctx context.Context, libraryID, relPath string) (Row, error)
	UpdateOverride(
		ctx context.Context,
		libraryID, relPath string,
		override StoredOverride,
		updatedAt time.Time,
		overriddenBy string,
	) error
	UpsertOriginal(
		ctx context.Context,
		libraryID, relPath string,
		original VideoFields,
		fileMtime time.Time,
		fileSize int64,
		probedAt time.Time,
	) error
	DeletePath(ctx context.Context, libraryID, relPath string) error
	MarkTrashed(ctx context.Context, libraryID, relPath string, trashedAt time.Time) error
	ClearTrashed(ctx context.Context, libraryID, relPath string) error
	Search(ctx context.Context, query SearchQuery) ([]SearchMatch, error)
	ListActiveIndexedPaths(ctx context.Context, libraryID string) ([]string, error)
}

// catalogStore is implemented by the Postgres metadata store for E-33 denorm queries.
type catalogStore interface {
	ListCatalogMoviesPage(
		ctx context.Context,
		libraryID string,
		limit, offset int,
	) ([]CatalogMovieRow, int, error)
	ListCatalogShowsPage(
		ctx context.Context,
		libraryID string,
		limit, offset int,
	) ([]CatalogShowRow, int, error)
	GetCatalogShowAgg(
		ctx context.Context,
		libraryID, showKey string,
	) (CatalogShowAgg, bool, error)
	CatalogShowExists(ctx context.Context, libraryID, showKey string) (bool, error)
	ListCatalogSeasonEpisodes(
		ctx context.Context,
		libraryID, showKey string,
		season, limit, offset int,
	) ([]CatalogEpisodeRow, int, error)
}

// NewService constructs a metadata service.
func NewService(
	media *mediafs.Service,
	accessService LibraryCatalog,
	store Repository,
	indexer *Indexer,
) *Service {
	return &Service{
		media:   media,
		access:  accessService,
		store:   store,
		indexer: indexer,
	}
}

// Indexer returns the background indexer.
func (s *Service) Indexer() *Indexer {
	if s == nil {
		return nil
	}

	return s.indexer
}

// ListIndexedPaths returns active (non-trash) indexed media paths for a library.
// Used by catalog request paths so discovery never walks the filesystem.
func (s *Service) ListIndexedPaths(ctx context.Context, libraryID string) ([]string, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return nil, nil
	}

	paths, err := s.store.ListActiveIndexedPaths(ctx, libraryID)
	if err != nil {
		return nil, fmt.Errorf("list indexed catalog paths: %w", err)
	}

	return paths, nil
}

// ListCatalogMoviesPage returns one film catalog page from denorm columns (E-33).
func (s *Service) ListCatalogMoviesPage(
	ctx context.Context,
	libraryID string,
	limit, offset int,
) ([]CatalogMovieRow, int, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return nil, 0, nil
	}
	store, ok := s.store.(catalogStore)
	if !ok {
		return nil, 0, nil
	}

	rows, total, err := store.ListCatalogMoviesPage(ctx, libraryID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list catalog movies: %w", err)
	}

	return rows, total, nil
}

// ListCatalogShowsPage returns one series catalog page from denorm columns (E-33).
func (s *Service) ListCatalogShowsPage(
	ctx context.Context,
	libraryID string,
	limit, offset int,
) ([]CatalogShowRow, int, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return nil, 0, nil
	}
	store, ok := s.store.(catalogStore)
	if !ok {
		return nil, 0, nil
	}

	rows, total, err := store.ListCatalogShowsPage(ctx, libraryID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list catalog shows: %w", err)
	}

	return rows, total, nil
}

// GetCatalogShowAgg returns season aggregates for one show_key (E-33).
func (s *Service) GetCatalogShowAgg(
	ctx context.Context,
	libraryID, showKey string,
) (CatalogShowAgg, bool, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return CatalogShowAgg{}, false, nil
	}
	store, ok := s.store.(catalogStore)
	if !ok {
		return CatalogShowAgg{}, false, nil
	}

	agg, found, err := store.GetCatalogShowAgg(ctx, libraryID, showKey)
	if err != nil {
		return CatalogShowAgg{}, false, fmt.Errorf("get catalog show: %w", err)
	}

	return agg, found, nil
}

// CatalogShowExists reports whether an active indexed show_key exists (E-33).
func (s *Service) CatalogShowExists(
	ctx context.Context,
	libraryID, showKey string,
) (bool, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return false, nil
	}
	store, ok := s.store.(catalogStore)
	if !ok {
		return false, nil
	}

	found, err := store.CatalogShowExists(ctx, libraryID, showKey)
	if err != nil {
		return false, fmt.Errorf("catalog show exists: %w", err)
	}

	return found, nil
}

// ListCatalogSeasonEpisodes returns episodes for one show season from denorm (E-33).
func (s *Service) ListCatalogSeasonEpisodes(
	ctx context.Context,
	libraryID, showKey string,
	season, limit, offset int,
) ([]CatalogEpisodeRow, int, error) {
	if s == nil || s.store == nil || libraryID == "" {
		return nil, 0, nil
	}
	store, ok := s.store.(catalogStore)
	if !ok {
		return nil, 0, nil
	}

	rows, total, err := store.ListCatalogSeasonEpisodes(
		ctx, libraryID, showKey, season, limit, offset,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("list catalog season episodes: %w", err)
	}

	return rows, total, nil
}

// DeleteForPath removes cached metadata for a media path.
func (s *Service) DeleteForPath(ctx context.Context, rawPath string) error {
	library, relPath, err := s.libraryRelPath(ctx, rawPath)
	if err != nil {
		return err
	}
	if library.ID == "" {
		return nil
	}

	delErr := s.store.DeletePath(ctx, library.ID, relPath)
	if delErr != nil {
		return fmt.Errorf("delete metadata path: %w", delErr)
	}

	return nil
}

// MarkTrashedForPath soft-deletes index rows for a path (and descendants) so catalog/search
// exclude them without joining trash_items.
func (s *Service) MarkTrashedForPath(ctx context.Context, rawPath string, trashedAt time.Time) error {
	library, relPath, err := s.libraryRelPath(ctx, rawPath)
	if err != nil {
		return err
	}
	if library.ID == "" {
		return nil
	}
	if trashedAt.IsZero() {
		trashedAt = time.Now().UTC()
	}

	markErr := s.store.MarkTrashed(ctx, library.ID, relPath, trashedAt)
	if markErr != nil {
		return fmt.Errorf("mark metadata trashed: %w", markErr)
	}

	return nil
}

// ClearTrashedForPath clears soft-delete flags after a recycle-bin restore.
func (s *Service) ClearTrashedForPath(ctx context.Context, rawPath string) error {
	library, relPath, err := s.libraryRelPath(ctx, rawPath)
	if err != nil {
		return err
	}
	if library.ID == "" {
		return nil
	}

	clearErr := s.store.ClearTrashed(ctx, library.ID, relPath)
	if clearErr != nil {
		return fmt.Errorf("clear metadata trashed: %w", clearErr)
	}

	return nil
}

// Search returns grouped hits for libraries the caller already decided are readable.
func (s *Service) Search(
	ctx context.Context,
	libraries []access.Library,
	opts SearchOptions,
) (SearchPage, error) {
	if s == nil || s.store == nil {
		return SearchPage{}, ErrServiceUnavailable
	}

	parsed := ParseSearchQuery(opts.Query)
	if len(libraries) == 0 || !parsed.Searchable() {
		return SearchPage{Hits: []SearchHit{}}, nil
	}
	tokens := parsed.Tokens

	ids := make([]string, 0, len(libraries))
	for _, library := range libraries {
		if library.ID != "" {
			ids = append(ids, library.ID)
		}
	}

	textParts := append(append([]string{}, tokens...), parsed.Phrases...)
	query := SearchQuery{
		LibraryIDs: ids,
		Tokens:     tokens,
		Phrases:    parsed.Phrases,
		Exclude:    parsed.Exclude,
		Text:       strings.Join(textParts, " "),
		YearFrom:   opts.YearFrom,
		YearTo:     opts.YearTo,
		Season:     parsed.Season,
		Episode:    parsed.Episode,
		ShowKey:    opts.ShowKey,
		Filters:    opts.Filters,
	}
	matches, err := s.store.Search(ctx, query)
	if err != nil {
		return SearchPage{}, fmt.Errorf("search metadata: %w", err)
	}

	page := PresentSearch(matches, libraries, opts, textParts)
	page = s.withSuggestion(ctx, page, ids, strings.Join(tokens, " "))

	return s.withStreamFacets(ctx, page, query, matches, libraries, opts)
}

type titleSuggester interface {
	SuggestTitle(ctx context.Context, libraryIDs []string, text string) (string, error)
}

func searchAllowsVideo(fileTypes []string) bool {
	if len(fileTypes) == 0 {
		return true
	}
	for _, fileType := range fileTypes {
		if strings.EqualFold(strings.TrimSpace(fileType), SearchFileTypeVideo) {
			return true
		}
	}

	return false
}

// Get returns metadata for a media path.
func (s *Service) Get(ctx context.Context, rawPath string) (MetadataResponse, error) {
	relPath, library, libraryType, err := s.resolveVideoMetadataPath(ctx, rawPath)
	if err != nil {
		return MetadataResponse{}, err
	}

	row, found, err := s.metadataRow(ctx, library.ID, relPath)
	if err != nil {
		return MetadataResponse{}, err
	}

	original := VideoFields{}
	var probedAt *time.Time
	var overriddenBy *string
	scheme := ""
	var raw map[string]string
	var fileSize *int64
	if found {
		original = row.Original
		probedAt = row.ProbedAt
		overriddenBy = row.OverriddenBy
		scheme = row.Scheme
		raw = row.ContainerRaw
		fileSize = row.FileSize
	}

	user, provider, providerSource := SplitRowLayers(row)
	resolved := ResolveFields(
		libraryType, relPath, original, user, provider, providerSource,
	)

	policy, err := s.writePolicy(ctx, library.ID)
	if err != nil {
		return MetadataResponse{}, err
	}

	return MetadataResponse{
		Path:                   relPath,
		LibraryType:            libraryType,
		FileWritesAllowed:      policy.AllowFileWrites && s.media != nil,
		DefaultTarget:          policy.DefaultTarget,
		UsesMetadataForDisplay: UsesMetadataForDisplay(libraryType),
		Source: SourceFields{
			Original: original,
			Override: user,
		},
		Effective:        resolved.Video,
		Fields:           resolved.Fields,
		FieldSources:     resolved.Sources,
		IdentityConflict: resolved.Conflict,
		FileValues:       DifferingFileValues(original, resolved.Video),
		FileWritable:     fileWritableKeys(scheme, relPath),
		Raw:              raw,
		FileSize:         fileSize,
		DisplayName:      DisplayName(libraryType, relPath, resolved.Video, StoredOverride{}),
		OverriddenBy:     overriddenBy,
		FilenameHint:     FilenameHintForPath(relPath),
		ProbedAt:         probedAt,
	}, nil
}

// Patch updates metadata for a media path.
func (s *Service) Patch(
	ctx context.Context,
	rawPath string,
	request PatchRequest,
	userID string,
) (MetadataResponse, error) {
	if s == nil || s.access == nil || s.store == nil {
		return MetadataResponse{}, ErrServiceUnavailable
	}

	return s.patch(ctx, rawPath, request, FormatUserOverriddenBy(userID))
}

const maxMetadataBulk = 100

// PatchMany applies one patch to each path. Failures are reported per path.
func (s *Service) PatchMany(
	ctx context.Context,
	paths []string,
	request PatchRequest,
	userID string,
) (BulkResult, error) {
	if s == nil || s.access == nil || s.store == nil {
		return BulkResult{}, ErrServiceUnavailable
	}
	if len(paths) == 0 || len(paths) > maxMetadataBulk {
		return BulkResult{}, ErrInvalidPatchValue
	}

	result := BulkResult{OK: []string{}, Failed: []BulkFailure{}}
	for _, path := range paths {
		_, err := s.Patch(ctx, path, request, userID)
		if err != nil {
			result.Failed = append(result.Failed, BulkFailure{Path: path, Error: bulkPatchError(err)})

			continue
		}
		result.OK = append(result.OK, path)
	}

	return result, nil
}

func bulkPatchError(err error) string {
	switch {
	case errors.Is(err, ErrNotVideo), errors.Is(err, mediafs.ErrInvalidPath), errors.Is(err, mediafs.ErrPathOutsideRoot):
		return "invalid path"
	case errors.Is(err, ErrUnknownLibrary), errors.Is(err, ErrNotFound):
		return "not found"
	case errors.Is(err, ErrFileWriteFailed):
		return "file write failed"
	default:
		return "metadata request failed"
	}
}

// RemapLibrary rebuilds container fields from stored raw tags. It does not run ffprobe.
func (s *Service) RemapLibrary(ctx context.Context, library access.Library) (int, error) {
	if s == nil || s.store == nil {
		return 0, ErrServiceUnavailable
	}

	paths, err := s.store.ListActiveIndexedPaths(ctx, library.ID)
	if err != nil {
		return 0, fmt.Errorf("list metadata for remap: %w", err)
	}

	start := time.Now()
	remapped := 0
	for _, relPath := range paths {
		if s.remapPath(ctx, library.ID, relPath) {
			remapped++
		}
	}

	observability.RecordMetadataRemap(remapped, time.Since(start))
	slog.Info("metadata remap finished",
		slog.String("action", "metadata.remap"),
		slog.String("library_id", library.ID),
		slog.Int("files", remapped),
	)

	return remapped, nil
}

func (s *Service) resolveVideoMetadataPath(
	ctx context.Context,
	rawPath string,
) (string, access.Library, access.LibraryType, error) {
	if s == nil || s.access == nil || s.store == nil {
		return "", access.Library{}, "", ErrServiceUnavailable
	}

	relPath := normalizeMediaPath(rawPath)
	if relPath == "" {
		return "", access.Library{}, "", mediafs.ErrInvalidPath
	}
	if !s.isVideoMediaPath(relPath) {
		return "", access.Library{}, "", ErrNotVideo
	}

	library, libraryType, err := s.libraryForPath(ctx, relPath)
	if err != nil {
		return "", access.Library{}, "", err
	}

	return relPath, library, libraryType, nil
}

func (s *Service) metadataRow(ctx context.Context, libraryID, relPath string) (Row, bool, error) {
	row, err := s.store.Get(ctx, libraryID, relPath)
	if errors.Is(err, ErrNotFound) {
		return Row{}, false, nil
	}
	if err != nil {
		return Row{}, false, fmt.Errorf("load metadata: %w", err)
	}

	return row, true, nil
}

func (s *Service) withSuggestion(ctx context.Context, page SearchPage, libraryIDs []string, text string) SearchPage {
	if page.Total > 0 || text == "" {
		return page
	}
	suggester, ok := s.store.(titleSuggester)
	if !ok {
		return page
	}
	suggestion, err := suggester.SuggestTitle(ctx, libraryIDs, text)
	if err != nil || suggestion == "" {
		return page
	}
	page.Suggestion = suggestion

	return page
}

func (s *Service) withStreamFacets(
	ctx context.Context,
	page SearchPage,
	query SearchQuery,
	matches []SearchMatch,
	libraries []access.Library,
	opts SearchOptions,
) (SearchPage, error) {
	if !searchAllowsVideo(opts.FileTypes) {
		page.Hits = []SearchHit{}
		page.Total = 0
	} else {
		err := s.addStreamFacets(ctx, &page.Facets, query, matches, libraries, opts)
		if err != nil {
			return SearchPage{}, err
		}
	}
	if page.Hits == nil {
		page.Hits = []SearchHit{}
	}

	return page, nil
}

func (s *Service) patch(
	ctx context.Context,
	rawPath string,
	request PatchRequest,
	overriddenBy string,
) (MetadataResponse, error) {
	switch request.Target {
	case PatchTargetOverride, PatchTargetLibrary:
		return s.patchOverride(ctx, rawPath, request.Fields, overriddenBy)
	case PatchTargetFile:
		return s.patchFile(ctx, rawPath, request.Fields, request.Tracks, overriddenBy)
	case "":
		return MetadataResponse{}, ErrInvalidTarget
	default:
		return MetadataResponse{}, ErrInvalidTarget
	}
}

func (s *Service) patchOverride(
	ctx context.Context,
	rawPath string,
	fields map[string]*jsonValue,
	overriddenBy string,
) (MetadataResponse, error) {
	relPath := normalizeMediaPath(rawPath)
	if relPath == "" {
		return MetadataResponse{}, mediafs.ErrInvalidPath
	}

	if !s.isVideoMediaPath(relPath) {
		return MetadataResponse{}, ErrNotVideo
	}

	library, _, err := s.libraryForPath(ctx, relPath)
	if err != nil {
		return MetadataResponse{}, err
	}

	current := StoredOverride{}
	row, err := s.store.Get(ctx, library.ID, relPath)
	if err == nil {
		current = row.Override
		if strings.HasPrefix(overriddenBy, overriddenByProviderPrefix) {
			current = StoredOverride{VideoFields: row.Provider}
		}
	} else if !errors.Is(err, ErrNotFound) {
		return MetadataResponse{}, fmt.Errorf("load metadata: %w", err)
	}

	updated, err := ApplyPatchFields(current, fields)
	if err != nil {
		return MetadataResponse{}, err
	}

	err = s.store.UpdateOverride(
		ctx,
		library.ID,
		relPath,
		updated,
		time.Now().UTC(),
		overriddenBy,
	)
	if err != nil {
		return MetadataResponse{}, fmt.Errorf("update override metadata: %w", err)
	}

	return s.Get(ctx, relPath)
}

func (s *Service) patchFile(
	ctx context.Context,
	rawPath string,
	fields map[string]*jsonValue,
	tracks []TrackEdit,
	overriddenBy string,
) (MetadataResponse, error) {
	write, err := s.prepareFileWrite(ctx, rawPath, fields, tracks, overriddenBy)
	if err != nil {
		return MetadataResponse{}, err
	}
	if s.runsInBackground(write) {
		return s.startWriteJob(ctx, write)
	}

	libraryOnly, err := s.runFileWrite(ctx, write, writeModeInline)
	if err != nil {
		return MetadataResponse{}, err
	}

	response, err := s.Get(ctx, write.relPath)
	if err != nil {
		return MetadataResponse{}, err
	}

	response.LibraryOnly = libraryOnly

	return response, nil
}

func (s *Service) persistAfterFileWrite(
	ctx context.Context,
	libraryID string,
	libraryType access.LibraryType,
	relPath, absPath string,
	override StoredOverride,
	fields map[string]*jsonValue,
	intended VideoFields,
	overriddenBy string,
) ([]string, error) {
	start := time.Now()
	probed, err := s.probeFile(ctx, absPath)
	if err != nil {
		observability.RecordMetadataProbe("error", time.Since(start))

		return nil, fmt.Errorf("%w: probe rewritten file: %w", ErrFileWriteFailed, err)
	}

	observability.RecordMetadataProbe("success", time.Since(start))

	info, err := os.Stat(absPath)
	if err != nil {
		return nil, fmt.Errorf("stat rewritten file: %w", err)
	}

	probed = placeMKVLevel70(libraryType, attachIdentityHashes(ctx, absPath, probed, VideoFields{}))
	err = s.store.UpsertOriginal(
		ctx,
		libraryID,
		relPath,
		probed,
		info.ModTime(),
		info.Size(),
		time.Now().UTC(),
	)
	if err != nil {
		return nil, fmt.Errorf("update original metadata: %w", err)
	}

	kept, libraryOnly := retainUnstoredFileFields(override, fields, intended, probed)
	err = s.store.UpdateOverride(
		ctx,
		libraryID,
		relPath,
		kept,
		time.Now().UTC(),
		overriddenBy,
	)
	if err != nil {
		return nil, fmt.Errorf("clear override after file write: %w", err)
	}

	if len(libraryOnly) > 0 {
		slog.Info("metadata file tags kept in library",
			"path", relPath,
			"library_only", libraryOnly,
		)
	}

	return libraryOnly, nil
}

func (s *Service) remapPath(ctx context.Context, libraryID, relPath string) bool {
	row, err := s.store.Get(ctx, libraryID, relPath)
	if err != nil {
		return false
	}
	raw := row.ContainerRaw
	if len(raw) == 0 {
		raw = row.Original.ProbeRaw
	}
	if len(raw) == 0 {
		return false
	}
	scheme := row.Scheme
	if scheme == "" {
		scheme = row.Original.ProbeScheme
	}
	if scheme == "" {
		scheme = SchemeGeneric
	}
	fields := RemapContainer(scheme, raw, row.Original)
	infoSize := int64(0)
	if row.FileSize != nil {
		infoSize = *row.FileSize
	}
	mtime := time.Now().UTC()
	if row.FileMtime != nil {
		mtime = *row.FileMtime
	}
	probed := time.Now().UTC()
	if row.ProbedAt != nil {
		probed = *row.ProbedAt
	}
	err = s.store.UpsertOriginal(ctx, libraryID, relPath, fields, mtime, infoSize, probed)
	if err != nil {
		slog.Warn("metadata remap failed",
			slog.String("action", "metadata.remap"),
			slog.String("library_id", libraryID),
			slog.String("path", relPath),
			slog.String("error", err.Error()),
		)

		return false
	}

	return true
}

func (s *Service) writeContainer(
	ctx context.Context,
	absPath, scheme string,
	tags map[string]string,
	fields VideoFields,
	tracks []TrackEdit,
) error {
	if matroskaFile(scheme, absPath) {
		return writeMatroska(ctx, absPath, tags, fields, tracks)
	}
	if len(tracks) > 0 {
		return WriteStreamEdits(ctx, absPath, tags, tracks)
	}
	if len(tags) == 0 {
		return nil
	}

	return s.writeFileTags(ctx, absPath, tags)
}

// writeMatroska never remuxes: ffmpeg flattens target levels, repeated
// actors, and nested characters. Without mkvpropedit the tags stay in the
// library and track edits are refused.
func writeMatroska(
	ctx context.Context,
	absPath string,
	tags map[string]string,
	fields VideoFields,
	tracks []TrackEdit,
) error {
	if len(tags) == 0 && len(tracks) == 0 {
		return nil
	}
	if !mkvpropeditAvailable() {
		if len(tracks) > 0 {
			return fmt.Errorf("%w: mkvpropedit is not installed", ErrFileWriteFailed)
		}
		slog.Warn("metadata file write skipped",
			slog.String("action", "metadata.write"),
			slog.String("reason", "mkvpropedit not installed"),
			slog.String("file", filepath.Base(absPath)),
		)

		return nil
	}
	var target *VideoFields
	if len(tags) > 0 {
		target = &fields
	}

	return WriteMKVTags(ctx, absPath, target, tracks)
}

func matroskaFile(scheme, absPath string) bool {
	if scheme != "" {
		return scheme == SchemeMatroska
	}
	switch strings.ToLower(filepath.Ext(absPath)) {
	case ".mkv", ".mk3d", ".webm":
		return true
	default:
		return false
	}
}

func (s *Service) writeFileTags(
	ctx context.Context,
	absPath string,
	tags map[string]string,
) error {
	if s.writeTags != nil {
		return s.writeTags(ctx, absPath, tags)
	}

	return WriteFileTags(ctx, absPath, tags)
}

func (s *Service) probeFile(ctx context.Context, absPath string) (VideoFields, error) {
	if s.probe != nil {
		return s.probe(ctx, absPath)
	}

	return ProbePathContext(ctx, absPath)
}

func (s *Service) libraryForPath(
	ctx context.Context,
	relPath string,
) (access.Library, access.LibraryType, error) {
	libraries, err := s.access.ListLibraries(ctx)
	if err != nil {
		return access.Library{}, "", fmt.Errorf("list libraries: %w", err)
	}

	library, ok := access.MatchLibrary(libraries, relPath)
	if !ok {
		return access.Library{}, "", fmt.Errorf("%w: %s", ErrUnknownLibrary, relPath)
	}

	return library, library.Type, nil
}

func (s *Service) libraryRelPath(
	ctx context.Context,
	rawPath string,
) (access.Library, string, error) {
	if s == nil || s.store == nil || s.access == nil {
		return access.Library{}, "", nil
	}

	relPath := normalizeMediaPath(rawPath)
	if relPath == "" {
		return access.Library{}, "", mediafs.ErrInvalidPath
	}

	library, _, lookupErr := s.libraryForPath(ctx, relPath)
	if lookupErr != nil {
		if errors.Is(lookupErr, ErrUnknownLibrary) {
			return access.Library{}, relPath, nil
		}

		return access.Library{}, "", fmt.Errorf("lookup library for path: %w", lookupErr)
	}

	return library, relPath, nil
}

func normalizeMediaPath(rawPath string) string {
	cleaned := strings.TrimSpace(rawPath)
	cleaned = strings.TrimPrefix(cleaned, "/")
	cleaned = filepath.ToSlash(cleaned)

	return cleaned
}

func (s *Service) isVideoMediaPath(relPath string) bool {
	if IsVideoExtension(filepath.Ext(relPath)) {
		return true
	}
	if s == nil || s.media == nil {
		return false
	}

	absPath, err := s.media.FilePath(relPath)
	if err != nil {
		return false
	}

	mimeType := mediafs.DetectMimeType(absPath, filepath.Ext(relPath), false)

	return strings.HasPrefix(mimeType, "video/")
}
