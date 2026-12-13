package metadata

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sudoStream/internal/access"
	"sudoStream/internal/mediafs"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

const (
	testLibraryID   = "lib-1"
	testLibrarySlug = "series"
)

var testWebMHeader = []byte{
	0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x10, 0x42, 0x82, 0x85, 0x77,
	0x65, 0x62, 0x6d, 0x00, 0x42, 0x87, 0x81, 0x02, 0x42, 0x85, 0x81, 0x02, 0x18, 0x53, 0x80, 0x67,
	0x01, 0x00, 0x00, 0x00, 0x00, 0x21, 0x5a, 0xf8, 0x11, 0x4d, 0x9b, 0x74, 0x01, 0x00, 0x00, 0x00,
	0x00, 0x00, 0x00, 0x8c, 0x4d, 0xbb, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x12, 0x53, 0xab,
	0x84, 0x15, 0x49, 0xa9, 0x66, 0x53, 0xac, 0x88, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x98,
}

type memoryRepository struct {
	rows      map[string]Row
	trashed   map[string]struct{}
	getErr    error
	updateErr error
}

func (m *memoryRepository) Get(_ context.Context, libraryID, relPath string) (Row, error) {
	if m.getErr != nil {
		return Row{}, m.getErr
	}

	row, ok := m.rows[m.key(libraryID, relPath)]
	if !ok {
		return Row{}, ErrNotFound
	}

	return row, nil
}

func (m *memoryRepository) UpdateOverride(
	_ context.Context,
	libraryID, relPath string,
	override StoredOverride,
	updatedAt time.Time,
	overriddenBy string,
) error {
	if m.updateErr != nil {
		return m.updateErr
	}

	key := m.key(libraryID, relPath)
	row := m.rows[key]
	row.LibraryID = libraryID
	row.RelPath = relPath
	row.OverrideAt = &updatedAt
	if strings.HasPrefix(overriddenBy, overriddenByProviderPrefix) {
		row.Provider = override.VideoFields
		row.ProviderKey = overriddenBy
		if row.OverriddenBy == nil || !strings.HasPrefix(*row.OverriddenBy, overriddenByUserPrefix) {
			row.OverriddenBy = &overriddenBy
		}
	} else {
		row.Override = override
		row.OverriddenBy = &overriddenBy
	}
	m.rows[key] = row

	return nil
}

func (m *memoryRepository) UpsertOriginal(
	_ context.Context,
	libraryID, relPath string,
	original VideoFields,
	fileMtime time.Time,
	fileSize int64,
	probedAt time.Time,
) error {
	if m.updateErr != nil {
		return m.updateErr
	}

	key := m.key(libraryID, relPath)
	row := m.rows[key]
	row.LibraryID = libraryID
	row.RelPath = relPath
	row.Original = original
	row.ContainerRaw = original.ProbeRaw
	row.Scheme = original.ProbeScheme
	row.FileMtime = &fileMtime
	row.FileSize = &fileSize
	row.ProbedAt = &probedAt
	m.rows[key] = row

	return nil
}

func (m *memoryRepository) DeletePath(_ context.Context, libraryID, relPath string) error {
	delete(m.rows, m.key(libraryID, relPath))

	return nil
}

func (m *memoryRepository) MarkTrashed(
	_ context.Context,
	libraryID, relPath string,
	_ time.Time,
) error {
	if m.trashed == nil {
		m.trashed = map[string]struct{}{}
	}
	for _, row := range m.rows {
		if row.LibraryID != libraryID {
			continue
		}
		if row.RelPath == relPath || strings.HasPrefix(row.RelPath, relPath+"/") {
			m.trashed[m.key(libraryID, row.RelPath)] = struct{}{}
		}
	}

	return nil
}

func (m *memoryRepository) ClearTrashed(_ context.Context, libraryID, relPath string) error {
	for key := range m.trashed {
		row, ok := m.rows[key]
		if !ok || row.LibraryID != libraryID {
			delete(m.trashed, key)

			continue
		}
		if row.RelPath == relPath || strings.HasPrefix(row.RelPath, relPath+"/") {
			delete(m.trashed, key)
		}
	}

	return nil
}

func (m *memoryRepository) isTrashed(libraryID, relPath string) bool {
	if m.trashed == nil {
		return false
	}
	_, ok := m.trashed[m.key(libraryID, relPath)]

	return ok
}

func (m *memoryRepository) Search(
	_ context.Context,
	query SearchQuery,
) ([]SearchMatch, error) {
	allowed := make(map[string]struct{}, len(query.LibraryIDs))
	for _, libraryID := range query.LibraryIDs {
		allowed[libraryID] = struct{}{}
	}

	matches := make([]SearchMatch, 0)
	for _, row := range m.rows {
		if _, ok := allowed[row.LibraryID]; !ok {
			continue
		}
		if access.IsHiddenRelPath(row.RelPath) || m.isTrashed(row.LibraryID, row.RelPath) {
			continue
		}

		document := BuildSearchDocument(row.RelPath, row.Original, row.Override.VideoFields)
		if !documentHasAllTokens(document, query.Tokens) {
			continue
		}

		denorm := CatalogDenormFrom(
			access.LibraryTypeSeries,
			row.RelPath,
			row.Original,
			row.Override,
		)
		index := BuildSearchIndex(
			access.LibraryTypeSeries,
			row.RelPath,
			row.Original,
			row.Override.VideoFields,
		)
		match := SearchMatch{
			LibraryID:    row.LibraryID,
			RelPath:      row.RelPath,
			DisplayName:  denorm.DisplayName,
			ShowTitle:    denorm.SortTitle,
			ShowKey:      denorm.ShowKey,
			SearchKind:   index.Kind,
			SearchTitle:  index.Title,
			Score:        1,
			Year:         denorm.Year,
			Season:       denorm.Season,
			Episode:      denorm.Episode,
			EpisodeTitle: denorm.EpisodeTitle,
		}
		if episodeField(query.Tokens, denorm.EpisodeTitle) == SearchFieldEpisodeTitle {
			match.EpisodeScore = 0.4
		}
		matches = append(matches, match)
	}

	return matches, nil
}

func (m *memoryRepository) ListActiveIndexedPaths(
	_ context.Context,
	libraryID string,
) ([]string, error) {
	paths := make([]string, 0)
	for _, row := range m.rows {
		if row.LibraryID != libraryID {
			continue
		}
		if row.RelPath == ".trash" || strings.HasPrefix(row.RelPath, ".trash/") {
			continue
		}
		if m.isTrashed(row.LibraryID, row.RelPath) {
			continue
		}
		paths = append(paths, row.RelPath)
	}

	return paths, nil
}

func (m *memoryRepository) ListCatalogMoviesPage(
	ctx context.Context,
	libraryID string,
	limit, offset int,
) ([]CatalogMovieRow, int, error) {
	_ = ctx
	paths, err := m.ListActiveIndexedPaths(ctx, libraryID)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]CatalogMovieRow, 0, len(paths))
	for _, relPath := range paths {
		denorm := CatalogDenormFrom(
			access.LibraryTypeFilm, relPath, VideoFields{}, StoredOverride{},
		)
		rows = append(rows, CatalogMovieRow{
			RelPath: relPath, Title: denorm.SortTitle, Year: denorm.Year,
		})
	}
	total := len(rows)
	if offset > total {
		return nil, total, nil
	}
	end := total
	if limit > 0 {
		end = min(offset+limit, total)
	}

	return rows[offset:end], total, nil
}

func (m *memoryRepository) ListCatalogShowsPage(
	ctx context.Context,
	libraryID string,
	limit, offset int,
) ([]CatalogShowRow, int, error) {
	_ = ctx
	paths, err := m.ListActiveIndexedPaths(ctx, libraryID)
	if err != nil {
		return nil, 0, err
	}
	type agg struct {
		name         string
		seasons      map[int]struct{}
		episodeCount int
		posterPath   string
	}
	byKey := map[string]*agg{}
	for _, relPath := range paths {
		row, _ := m.Get(ctx, libraryID, relPath)
		denorm := CatalogDenormFrom(
			access.LibraryTypeSeries, relPath, row.Original, row.Override,
		)
		if denorm.ShowKey == "" {
			continue
		}
		entry, ok := byKey[denorm.ShowKey]
		if !ok {
			entry = &agg{
				name: denorm.SortTitle, seasons: map[int]struct{}{}, posterPath: relPath,
			}
			byKey[denorm.ShowKey] = entry
		}
		entry.episodeCount++
		season := 0
		if denorm.Season != nil {
			season = *denorm.Season
		}
		entry.seasons[season] = struct{}{}
	}
	rows := make([]CatalogShowRow, 0, len(byKey))
	for key, entry := range byKey {
		rows = append(rows, CatalogShowRow{
			ShowKey: key, Name: entry.name, SeasonCount: len(entry.seasons),
			EpisodeCount: entry.episodeCount, PosterPath: entry.posterPath,
		})
	}
	total := len(rows)
	if offset > total {
		return nil, total, nil
	}
	end := total
	if limit > 0 {
		end = min(offset+limit, total)
	}

	return rows[offset:end], total, nil
}

func (m *memoryRepository) GetCatalogShowAgg(
	ctx context.Context,
	libraryID, showKey string,
) (CatalogShowAgg, bool, error) {
	paths, err := m.ListActiveIndexedPaths(ctx, libraryID)
	if err != nil {
		return CatalogShowAgg{}, false, err
	}
	counts := map[int]int{}
	name, posterPath := "", ""
	for _, relPath := range paths {
		row, _ := m.Get(ctx, libraryID, relPath)
		denorm := CatalogDenormFrom(
			access.LibraryTypeSeries, relPath, row.Original, row.Override,
		)
		if denorm.ShowKey != showKey {
			continue
		}
		if name == "" {
			name = denorm.SortTitle
		}
		if posterPath == "" || relPath < posterPath {
			posterPath = relPath
		}
		season := 0
		if denorm.Season != nil {
			season = *denorm.Season
		}
		counts[season]++
	}
	if len(counts) == 0 {
		return CatalogShowAgg{}, false, nil
	}
	seasons := make([]CatalogSeasonCount, 0, len(counts))
	for season, count := range counts {
		seasons = append(seasons, CatalogSeasonCount{Season: season, EpisodeCount: count})
	}

	return CatalogShowAgg{
		ShowKey: showKey, Name: name, PosterPath: posterPath, Seasons: seasons,
	}, true, nil
}

func (m *memoryRepository) CatalogShowExists(
	ctx context.Context,
	libraryID, showKey string,
) (bool, error) {
	_, ok, err := m.GetCatalogShowAgg(ctx, libraryID, showKey)

	return ok, err
}

func (m *memoryRepository) ListCatalogSeasonEpisodes(
	ctx context.Context,
	libraryID, showKey string,
	season, limit, offset int,
) ([]CatalogEpisodeRow, int, error) {
	paths, err := m.ListActiveIndexedPaths(ctx, libraryID)
	if err != nil {
		return nil, 0, err
	}
	rows := make([]CatalogEpisodeRow, 0)
	for _, relPath := range paths {
		row, _ := m.Get(ctx, libraryID, relPath)
		denorm := CatalogDenormFrom(
			access.LibraryTypeSeries, relPath, row.Original, row.Override,
		)
		if denorm.ShowKey != showKey {
			continue
		}
		seasonNum := 0
		if denorm.Season != nil {
			seasonNum = *denorm.Season
		}
		if seasonNum != season {
			continue
		}
		rows = append(rows, CatalogEpisodeRow{
			RelPath: relPath, Title: denorm.DisplayName,
			Season: denorm.Season, Episode: denorm.Episode, EpisodeTitle: denorm.EpisodeTitle,
		})
	}
	total := len(rows)
	if offset > total {
		return nil, total, nil
	}
	end := total
	if limit > 0 {
		end = min(offset+limit, total)
	}

	return rows[offset:end], total, nil
}

func documentHasAllTokens(document string, tokens []string) bool {
	haystack := strings.ToLower(document)
	for _, token := range tokens {
		if !strings.Contains(haystack, strings.ToLower(token)) {
			return false
		}
	}

	return true
}

func (m *memoryRepository) key(libraryID, relPath string) string {
	return libraryID + "|" + relPath
}

type memoryAccess struct {
	libraries []access.Library
}

func (m *memoryAccess) ListLibraries(context.Context) ([]access.Library, error) {
	return m.libraries, nil
}

var errBoom = errors.New("boom")

type errAccess struct {
	err error
}

func (m errAccess) ListLibraries(context.Context) ([]access.Library, error) {
	return nil, m.err
}

func seriesCatalog() *memoryAccess {
	return &memoryAccess{
		libraries: []access.Library{{
			ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
			Roots: []string{testLibrarySlug, "friends"},
		}},
	}
}

func TestService_Search_SceneReleaseFilename(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"search finds scene-release filename friends even when JSON title is empty",
		func(a *allure.Context) {
			t := a.T()
			relPath := "friends/[linuxisos.ru].friends.s01.e01.mkv"
			repo := &memoryRepository{rows: map[string]Row{
				testLibraryID + "|" + relPath: {
					LibraryID: testLibraryID,
					RelPath:   relPath,
				},
			}}
			svc := NewService(nil, seriesCatalog(), repo, nil)

			page, err := svc.Search(
				context.Background(),
				seriesCatalog().libraries,
				SearchOptions{Query: "friends", Limit: 28},
			)
			if err != nil {
				t.Fatalf("search: %v", err)
			}
			if page.Total != 1 || len(page.Hits) != 1 {
				t.Fatalf("hits=%d total=%d", len(page.Hits), page.Total)
			}
			if page.Hits[0].Path != relPath {
				t.Fatalf("path=%q", page.Hits[0].Path)
			}
			if page.Hits[0].ShowKey == "" {
				t.Fatal("expected series showKey")
			}
			if page.Hits[0].Kind != SearchHitSeries {
				t.Fatalf("kind=%q", page.Hits[0].Kind)
			}
		},
	)
}

func TestService_GetAndPatchOverride(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"metadata service merges override and returns display name",
		func(a *allure.Context) {
			t := a.T()
			title := "Embedded"
			show := "Demo"
			season := 1
			episode := 1

			repo := &memoryRepository{rows: map[string]Row{
				"lib-1|series/Demo/S01E01.mkv": {
					LibraryID: testLibraryID,
					RelPath:   "series/Demo/S01E01.mkv",
					Original: VideoFields{
						Title:   &title,
						Show:    &show,
						Season:  &season,
						Episode: &episode,
					},
				},
			}}

			accessService := &memoryAccess{
				libraries: []access.Library{{
					ID:      testLibraryID,
					Slug:    testLibrarySlug,
					RelPath: testLibrarySlug,
					Name:    testLibrarySlug,
					Type:    access.LibraryTypeSeries,
				}},
			}

			service := &Service{
				media:   nil,
				access:  accessService,
				store:   repo,
				indexer: nil,
			}

			response, err := service.Get(context.Background(), "series/Demo/S01E01.mkv")
			if err != nil {
				t.Fatalf("get metadata: %v", err)
			}

			if response.DisplayName != "Demo — S01E01" {
				t.Fatalf("unexpected display name: %q", response.DisplayName)
			}

			overrideTitle := "Override Pilot"
			patched, err := service.Patch(
				context.Background(),
				"series/Demo/S01E01.mkv",
				PatchRequest{
					Target: PatchTargetOverride,
					Fields: map[string]*jsonValue{
						fieldTitle: {raw: overrideTitle},
					},
				},
				"user-1",
			)
			if err != nil {
				t.Fatalf("patch metadata: %v", err)
			}

			if patched.Effective.Title == nil || *patched.Effective.Title != overrideTitle {
				t.Fatalf(
					"expected override title in effective fields, got %#v",
					patched.Effective.Title,
				)
			}
		},
	)
}

func TestService_PatchMany(t *testing.T) {
	t.Parallel()

	allure.Test(t, "bulk patch applies an override and rejects an empty list", func(a *allure.Context) {
		t := a.T()
		title := "Embedded"
		repo := &memoryRepository{rows: map[string]Row{
			"lib-1|series/Demo/S01E01.mkv": {
				LibraryID: testLibraryID,
				RelPath:   "series/Demo/S01E01.mkv",
				Original:  VideoFields{Title: &title},
			},
		}}
		service := &Service{
			access: &memoryAccess{
				libraries: []access.Library{{
					ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
				}},
			},
			store: repo,
		}

		_, err := service.PatchMany(context.Background(), nil, PatchRequest{Target: PatchTargetOverride}, "user-1")
		if !errors.Is(err, ErrInvalidPatchValue) {
			t.Fatalf("empty list: %v", err)
		}

		var missing *Service
		_, err = missing.PatchMany(context.Background(), []string{"series/a.mkv"}, PatchRequest{Target: PatchTargetOverride}, "user-1")
		if !errors.Is(err, ErrServiceUnavailable) {
			t.Fatalf("nil service: %v", err)
		}

		result, err := service.PatchMany(context.Background(), []string{
			"series/Demo/S01E01.mkv",
			"notes.txt",
		}, PatchRequest{
			Target: PatchTargetOverride,
			Fields: map[string]*jsonValue{fieldTitle: {raw: "Bulk"}},
		}, "user-1")
		if err != nil {
			t.Fatalf("patch many: %v", err)
		}
		if len(result.OK) != 1 || result.OK[0] != "series/Demo/S01E01.mkv" {
			t.Fatalf("ok=%v", result.OK)
		}
		if len(result.Failed) != 1 || result.Failed[0].Error != "invalid path" {
			t.Fatalf("failed=%v", result.Failed)
		}
	})
}

func TestService_PatchFileTargetRejected(t *testing.T) {
	t.Parallel()

	allure.Test(t, "file target is rejected before phase 5", func(a *allure.Context) {
		t := a.T()
		service := &Service{
			access: &memoryAccess{
				libraries: []access.Library{{
					ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
				}},
			},
			store: &memoryRepository{rows: map[string]Row{}},
		}

		_, err := service.Patch(context.Background(), "series/Demo/S01E01.mkv", PatchRequest{
			Target: PatchTargetFile,
			Fields: map[string]*jsonValue{},
		}, "user-1")
		if !errors.Is(err, ErrFileTargetUnsupported) {
			t.Fatalf("expected ErrFileTargetUnsupported, got %v", err)
		}
	})
}

func newSeriesService() *Service {
	return &Service{
		access: &memoryAccess{
			libraries: []access.Library{{
				ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
			}},
		},
		store: &memoryRepository{rows: map[string]Row{}},
	}
}

func TestService_GetRejectsNonVideoAndUnknownLibrary(t *testing.T) {
	t.Parallel()

	allure.Test(t, "get returns typed errors for bad paths", func(a *allure.Context) {
		t := a.T()
		service := newSeriesService()

		_, err := service.Get(context.Background(), "series/notes.txt")
		if !errors.Is(err, ErrNotVideo) {
			t.Fatalf("expected ErrNotVideo, got %v", err)
		}

		_, err = service.Get(context.Background(), "unknown/clip.mkv")
		if !errors.Is(err, ErrUnknownLibrary) {
			t.Fatalf("expected ErrUnknownLibrary, got %v", err)
		}

		_, err = service.Get(context.Background(), "")
		if err == nil {
			t.Fatal("expected error for empty path")
		}
	})
}

func TestService_GetAcceptsExtensionlessVideo(t *testing.T) {
	t.Parallel()

	allure.Test(t, "extensionless webm is accepted via MIME sniffing", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		mediaDir := filepath.Join(root, testLibrarySlug, "Demo")
		err := os.MkdirAll(mediaDir, 0o750)
		if err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		// Minimal WebM EBML header; enough for http.DetectContentType → video/webm.
		mediaPath := filepath.Join(mediaDir, "SHORTNAME")
		err = os.WriteFile(mediaPath, testWebMHeader, 0o600)
		if err != nil {
			t.Fatalf("write fixture: %v", err)
		}

		media, err := mediafs.New(root)
		if err != nil {
			t.Fatalf("mediafs: %v", err)
		}

		service := &Service{
			media: media,
			access: &memoryAccess{
				libraries: []access.Library{{
					ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
				}},
			},
			store: &memoryRepository{rows: map[string]Row{}},
		}

		_, err = service.Get(context.Background(), testLibrarySlug+"/Demo/SHORTNAME")
		if err != nil {
			t.Fatalf("expected extensionless webm metadata, got %v", err)
		}
	})
}

func TestService_GetMissingRowReturnsHeuristicResponse(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"get without stored row falls back to filename heuristics",
		func(a *allure.Context) {
			t := a.T()
			service := newSeriesService()

			response, err := service.Get(context.Background(), "series/Demo/S02E04.mkv")
			if err != nil {
				t.Fatalf("get metadata: %v", err)
			}
			if response.ProbedAt != nil {
				t.Fatalf("expected nil probed_at, got %#v", response.ProbedAt)
			}
			if response.Effective.Season == nil || *response.Effective.Season != 2 {
				t.Fatalf("expected heuristic season, got %#v", response.Effective.Season)
			}
		},
	)
}

func TestService_PatchLibraryTarget(t *testing.T) {
	t.Parallel()

	allure.Test(t, "library patch target writes the user title", func(a *allure.Context) {
		t := a.T()
		service := newSeriesService()
		const title = "Batman"

		patched, err := service.Patch(context.Background(), "series/Demo/S01E01.mkv", PatchRequest{
			Target: PatchTargetLibrary,
			Fields: map[string]*jsonValue{fieldTitle: {raw: title}},
		}, "user-1")
		if err != nil {
			t.Fatalf("patch metadata: %v", err)
		}
		if patched.Effective.Title == nil || *patched.Effective.Title != title {
			t.Fatalf("expected library title, got %#v", patched.Effective.Title)
		}
		if patched.FieldSources["title"] != SourceUser {
			t.Fatalf("expected user source, got %#v", patched.FieldSources)
		}
		if len(patched.FileWritable) == 0 {
			t.Fatal("expected a writable key set")
		}
	})
}

func TestService_PatchRejectsInvalidTargets(t *testing.T) {
	t.Parallel()

	allure.Test(t, "patch rejects empty and unknown targets", func(a *allure.Context) {
		t := a.T()
		service := newSeriesService()

		for _, target := range []PatchTarget{"", "bogus"} {
			_, err := service.Patch(context.Background(), "series/Demo/S01E01.mkv", PatchRequest{
				Target: target,
				Fields: map[string]*jsonValue{},
			}, "user-1")
			if !errors.Is(err, ErrInvalidTarget) {
				t.Fatalf("target %q: expected ErrInvalidTarget, got %v", target, err)
			}
		}
	})
}

func TestService_ErrorPaths(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"store and access failures surface as wrapped or typed errors",
		func(a *allure.Context) {
			t := a.T()
			ctx := context.Background()
			const videoPath = "series/Demo/S01E01.mkv"

			getErrService := &Service{
				access: seriesCatalog(),
				store:  &memoryRepository{rows: map[string]Row{}, getErr: errBoom},
			}
			_, err := getErrService.Get(ctx, videoPath)
			if err == nil || errors.Is(err, ErrNotFound) {
				t.Fatalf("expected wrapped load error, got %v", err)
			}

			listErrService := &Service{
				access: errAccess{err: errBoom},
				store:  &memoryRepository{rows: map[string]Row{}},
			}
			_, err = listErrService.Get(ctx, videoPath)
			if err == nil {
				t.Fatal("expected list libraries error from Get")
			}
			_, err = listErrService.Patch(ctx, videoPath, PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
			}, "user-1")
			if err == nil {
				t.Fatal("expected list libraries error from Patch")
			}

			updateErrService := &Service{
				access: seriesCatalog(),
				store:  &memoryRepository{rows: map[string]Row{}, updateErr: errBoom},
			}
			_, err = updateErrService.Patch(ctx, videoPath, PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
			}, "user-1")
			if err == nil {
				t.Fatal("expected update override error")
			}

			invalidValueService := newSeriesService()
			_, err = invalidValueService.Patch(ctx, videoPath, PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{fieldSeason: {raw: "not-an-int"}},
			}, "user-1")
			if !errors.Is(err, ErrInvalidPatchValue) {
				t.Fatalf("expected ErrInvalidPatchValue, got %v", err)
			}
		},
	)
}

func TestService_NilReceiverAndIndexerGuards(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"nil service reports unavailable and Indexer guards nil",
		func(a *allure.Context) {
			t := a.T()
			var service *Service

			_, err := service.Get(context.Background(), "series/Demo/S01E01.mkv")
			if !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("expected ErrServiceUnavailable from Get, got %v", err)
			}

			_, err = service.Patch(context.Background(), "series/Demo/S01E01.mkv", PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{},
			}, "user-1")
			if !errors.Is(err, ErrServiceUnavailable) {
				t.Fatalf("expected ErrServiceUnavailable from Patch, got %v", err)
			}

			if service.Indexer() != nil {
				t.Fatal("expected nil Indexer for nil service")
			}

			configured := newSeriesService()
			if configured.Indexer() != nil {
				t.Fatal("expected nil Indexer when none configured")
			}
		},
	)
}

func newSeriesServiceWithMedia(t *testing.T) (*Service, string) {
	t.Helper()

	root := t.TempDir()
	mediaDir := filepath.Join(root, testLibrarySlug, "Demo")
	err := os.MkdirAll(mediaDir, 0o750)
	if err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	mediaPath := filepath.Join(mediaDir, "S01E01.mp4")
	err = os.WriteFile(mediaPath, testWebMHeader, 0o600)
	if err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	media, err := mediafs.New(root)
	if err != nil {
		t.Fatalf("mediafs: %v", err)
	}

	return &Service{
		media:  media,
		access: seriesCatalog(),
		store:  &memoryRepository{rows: map[string]Row{}},
	}, testLibrarySlug + "/Demo/S01E01.mp4"
}

const testFilePatchTitle = "File Title"

func TestService_PatchFileTarget_HappyPath(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"patch file target writes tags and re-probes original fields",
		func(a *allure.Context) {
			t := a.T()
			service, relPath := newSeriesServiceWithMedia(t)
			probedTitle := testFilePatchTitle

			service.writeTags = func(_ context.Context, _ string, tags map[string]string) error {
				if tags["title"] != testFilePatchTitle {
					t.Fatalf("write tags: got %#v", tags)
				}

				return nil
			}
			service.probe = func(context.Context, string) (VideoFields, error) {
				return VideoFields{Title: &probedTitle}, nil
			}

			patched, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldTitle: {raw: testFilePatchTitle}},
			}, "user-1")
			if err != nil {
				t.Fatalf("patch file: %v", err)
			}
			if patched.Effective.Title == nil || *patched.Effective.Title != probedTitle {
				t.Fatalf("effective title: got %#v", patched.Effective.Title)
			}
			if patched.ProbedAt == nil {
				t.Fatal("expected probed_at after file patch")
			}
			if patched.OverriddenBy == nil ||
				*patched.OverriddenBy != FormatUserOverriddenBy("user-1") {
				t.Fatalf("expected overridden_by user, got %#v", patched.OverriddenBy)
			}
			if patched.Source.Override.Title != nil {
				t.Fatalf(
					"expected override title cleared after file write, got %#v",
					patched.Source.Override.Title,
				)
			}
			if len(patched.LibraryOnly) != 0 {
				t.Fatalf("expected no library-only keys, got %#v", patched.LibraryOnly)
			}
		},
	)
}

func TestService_PatchFileTarget_KeepsDroppedContainerTags(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"file write keeps override when the container drops tags",
		func(a *allure.Context) {
			t := a.T()
			service, relPath := newSeriesServiceWithMedia(t)
			studio := "Keep Studio"
			_, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{fieldStudio: {raw: studio}},
			}, "user-1")
			if err != nil {
				t.Fatalf("seed override: %v", err)
			}

			title := testFilePatchTitle
			actor := "Matt LeBlanc"
			var written map[string]string
			service.writeTags = func(_ context.Context, _ string, tags map[string]string) error {
				written = tags

				return nil
			}
			service.probe = func(context.Context, string) (VideoFields, error) {
				return VideoFields{Title: &title}, nil
			}

			patched, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{
					fieldTitle:  {raw: title},
					fieldActors: {raw: []any{actor}},
				},
			}, "user-1")
			if err != nil {
				t.Fatalf("patch file: %v", err)
			}
			if written["title"] != title || written["actor"] != actor {
				t.Fatalf("tags sent to the file: %#v", written)
			}
			if patched.Source.Original.Title == nil || *patched.Source.Original.Title != title {
				t.Fatalf("original title: %#v", patched.Source.Original.Title)
			}
			if patched.Source.Override.Title != nil {
				t.Fatalf("round-tripped title should leave the override, got %#v", patched.Source.Override.Title)
			}
			if len(patched.Source.Override.Actors) != 1 || patched.Source.Override.Actors[0] != actor {
				t.Fatalf("dropped actors should stay in the override, got %#v", patched.Source.Override.Actors)
			}
			if patched.Source.Override.Studio == nil || *patched.Source.Override.Studio != studio {
				t.Fatalf("unpatched override studio: %#v", patched.Source.Override.Studio)
			}
			if len(patched.LibraryOnly) != 1 || patched.LibraryOnly[0] != fieldActors {
				t.Fatalf("library_only: %#v", patched.LibraryOnly)
			}
			if patched.Effective.Title == nil || *patched.Effective.Title != title {
				t.Fatalf("effective title: %#v", patched.Effective.Title)
			}
			if len(patched.Effective.Actors) != 1 || patched.Effective.Actors[0] != actor {
				t.Fatalf("effective actors: %#v", patched.Effective.Actors)
			}
		},
	)
}

func TestService_PatchFileTarget_NullKeepsOverride(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"null file title clears container tag but keeps override",
		func(a *allure.Context) {
			t := a.T()
			service, relPath := newSeriesServiceWithMedia(t)
			overrideTitle := "FromOverride"
			_, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetOverride,
				Fields: map[string]*jsonValue{fieldTitle: {raw: overrideTitle}},
			}, "user-1")
			if err != nil {
				t.Fatalf("seed override: %v", err)
			}

			service.writeTags = func(_ context.Context, _ string, tags map[string]string) error {
				if tags["title"] != "" {
					t.Fatalf("expected empty title tag, got %#v", tags)
				}

				return nil
			}
			service.probe = func(context.Context, string) (VideoFields, error) {
				return VideoFields{}, nil
			}

			patched, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldTitle: nil},
			}, "user-1")
			if err != nil {
				t.Fatalf("patch file null: %v", err)
			}
			if patched.Source.Original.Title != nil {
				t.Fatalf("expected empty original title, got %#v", patched.Source.Original.Title)
			}
			if patched.Source.Override.Title == nil ||
				*patched.Source.Override.Title != overrideTitle {
				t.Fatalf("expected override kept, got %#v", patched.Source.Override.Title)
			}
			if patched.Effective.Title == nil || *patched.Effective.Title != overrideTitle {
				t.Fatalf("expected effective from override, got %#v", patched.Effective.Title)
			}
		},
	)
}

func TestService_PatchFileTarget_WriteError(t *testing.T) {
	t.Parallel()

	allure.Test(t, "patch file target surfaces writeTags failures", func(a *allure.Context) {
		t := a.T()
		service, relPath := newSeriesServiceWithMedia(t)
		service.writeTags = func(context.Context, string, map[string]string) error {
			return errBoom
		}

		_, err := service.Patch(context.Background(), relPath, PatchRequest{
			Target: PatchTargetFile,
			Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
		}, "user-1")
		if err == nil || !errors.Is(err, errBoom) {
			t.Fatalf("expected write error, got %v", err)
		}
	})
}

func TestService_PatchFileTarget_ProbeError(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"patch file target surfaces probe failures after write",
		func(a *allure.Context) {
			t := a.T()
			service, relPath := newSeriesServiceWithMedia(t)
			service.writeTags = func(context.Context, string, map[string]string) error {
				return nil
			}
			service.probe = func(context.Context, string) (VideoFields, error) {
				return VideoFields{}, errBoom
			}

			_, err := service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
			}, "user-1")
			if err == nil {
				t.Fatal("expected probe error")
			}
		},
	)
}

func TestService_PatchFileTarget_InvalidFields(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"patch file target validates media type and patch values",
		func(a *allure.Context) {
			t := a.T()
			service, relPath := newSeriesServiceWithMedia(t)

			_, err := service.Patch(context.Background(), "series/notes.txt", PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
			}, "user-1")
			if !errors.Is(err, ErrNotVideo) {
				t.Fatalf("expected ErrNotVideo, got %v", err)
			}

			_, err = service.Patch(context.Background(), "unknown/clip.mkv", PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldTitle: {raw: "X"}},
			}, "user-1")
			if !errors.Is(err, ErrUnknownLibrary) {
				t.Fatalf("expected ErrUnknownLibrary, got %v", err)
			}

			_, err = service.Patch(context.Background(), relPath, PatchRequest{
				Target: PatchTargetFile,
				Fields: map[string]*jsonValue{fieldSeason: {raw: "not-an-int"}},
			}, "user-1")
			if !errors.Is(err, ErrInvalidPatchValue) {
				t.Fatalf("expected ErrInvalidPatchValue, got %v", err)
			}
		},
	)
}
