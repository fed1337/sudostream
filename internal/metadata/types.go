// Package metadata indexes and serves cached video metadata.
package metadata

import (
	"encoding/json"
	"errors"
	"fmt"
	"sudoStream/internal/access"
	"time"
)

var (
	// ErrNotFound is returned when no metadata row exists for a path.
	ErrNotFound = errors.New("metadata not found")
	// ErrNotVideo is returned when the path is not a supported video file.
	ErrNotVideo = errors.New("path is not a supported video file")
	// ErrFileTargetUnsupported is returned when PATCH target=file is requested without a media service.
	ErrFileTargetUnsupported = errors.New("file metadata editing is not supported yet")
	// ErrFileWriteFailed is returned when the ffmpeg metadata remux fails.
	ErrFileWriteFailed = errors.New("file metadata write failed")
	// ErrInvalidTarget is returned when PATCH target is not recognized.
	ErrInvalidTarget = errors.New("invalid metadata patch target")
	// ErrInvalidPatchValue is returned when a patch field has an unsupported value.
	ErrInvalidPatchValue = errors.New("invalid metadata patch value")
	// ErrServiceUnavailable is returned when the metadata service is not configured.
	ErrServiceUnavailable = errors.New("metadata service unavailable")
	// ErrUnknownLibrary is returned when a path does not belong to a registered library.
	ErrUnknownLibrary = errors.New("unknown library for path")
)

// PatchTarget selects where metadata writes are applied.
type PatchTarget string

const (
	// PatchTargetOverride writes to per-file DB overrides.
	PatchTargetOverride PatchTarget = "override"
	// PatchTargetLibrary is the dialog name for a database-only save.
	PatchTargetLibrary PatchTarget = "library"
	// PatchTargetFile writes embedded tags via ffmpeg.
	PatchTargetFile PatchTarget = "file"
)

// VideoFields holds normalized video metadata keys shared by original, override, and effective.
//
//nolint:tagliatelle // Metadata API and DB schema use snake_case keys per I3 plan.
type VideoFields struct {
	Title          *string  `json:"title,omitempty"`
	SortTitle      *string  `json:"sort_title,omitempty"`
	OriginalTitle  *string  `json:"original_title,omitempty"`
	EpisodeTitle   *string  `json:"episode_title,omitempty"`
	Show           *string  `json:"show,omitempty"`
	Season         *int     `json:"season,omitempty"`
	Episode        *int     `json:"episode,omitempty"`
	Year           *int     `json:"year,omitempty"`
	ReleaseDate    *string  `json:"release_date,omitempty"`
	Description    *string  `json:"description,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	Tags           []string `json:"tags,omitempty"`
	Directors      []string `json:"directors,omitempty"`
	Actors         []string `json:"actors,omitempty"`
	Writers        []string `json:"writers,omitempty"`
	Producers      []string `json:"producers,omitempty"`
	AudioLanguages []string `json:"audio_languages,omitempty"`
	Studio         *string  `json:"studio,omitempty"`
	Collection     *string  `json:"collection,omitempty"`
	Cast           []Person `json:"cast,omitempty"`
	Crew           []Person `json:"crew,omitempty"`
	// mkvLevel70 is TITLE at Matroska target 70. The indexer places it on show or collection.
	mkvLevel70       string         `json:"-"`
	Composer         *string        `json:"composer,omitempty"`
	Language         *string        `json:"language,omitempty"`
	Country          *string        `json:"country,omitempty"`
	ContentRating    *string        `json:"content_rating,omitempty"`
	DurationSeconds  *float64       `json:"duration_seconds,omitempty"`
	VideoCodec       *string        `json:"video_codec,omitempty"`
	AudioCodec       *string        `json:"audio_codec,omitempty"`
	Width            *int           `json:"width,omitempty"`
	Height           *int           `json:"height,omitempty"`
	FrameRate        *string        `json:"frame_rate,omitempty"`
	Bitrate          *int64         `json:"bitrate,omitempty"`
	AudioChannels    *int           `json:"audio_channels,omitempty"`
	PixFmt           *string        `json:"pix_fmt,omitempty"`
	ColorTransfer    *string        `json:"color_transfer,omitempty"`
	ColorPrimaries   *string        `json:"color_primaries,omitempty"`
	ColorSpace       *string        `json:"color_space,omitempty"`
	VideoStreamCount *int           `json:"video_stream_count,omitempty"`
	ContainerStart   *float64       `json:"container_start,omitempty"`
	Streams          []MediaStream  `json:"streams,omitempty"`
	Chapters         []MediaChapter `json:"chapters,omitempty"`
	IMDBID           *string        `json:"imdb_id,omitempty"`
	TMDBID           *string        `json:"tmdb_id,omitempty"`
	TVDBID           *string        `json:"tvdb_id,omitempty"`
	TvmazeID         *string        `json:"tvmaze_id,omitempty"`
	// System-owned identity hashes (scan-time; never overwritten; not PATCH-editable).
	MovieHash    *string `json:"movie_hash,omitempty"`
	Ed2kHash     *string `json:"ed2k_hash,omitempty"`
	HashFileSize *int64  `json:"hash_file_size,omitempty"` // size when hashes were computed
	// ProbeScheme and ProbeRaw are the container capture. They are not part of
	// the stored original_fields document.
	ProbeScheme string            `json:"-"`
	ProbeRaw    map[string]string `json:"-"`
}

// SourceFields separates cached original tags from DB overrides.
type SourceFields struct {
	Original VideoFields `json:"original"`
	Override VideoFields `json:"override"`
}

// StoredOverride is the override_fields JSON document.
// Absent/nil keys mean "leave original"; JSON null on PATCH removes the key
// so effective falls back to the file (original) value.
type StoredOverride struct {
	VideoFields
}

// FilenameHint holds season/episode parsed from the basename (never persisted).
type FilenameHint struct {
	Season  *int `json:"season,omitempty"`
	Episode *int `json:"episode,omitempty"`
}

// MetadataResponse is returned by GET /api/metadata/*path.
//
//nolint:revive,tagliatelle // MetadataResponse is the public API shape referenced by OpenAPI.
type MetadataResponse struct {
	Path                   string             `json:"path"`
	LibraryType            access.LibraryType `json:"library_type"`
	UsesMetadataForDisplay bool               `json:"uses_metadata_for_display"`
	Source                 SourceFields       `json:"source"`
	Effective              VideoFields        `json:"effective"`
	DisplayName            string             `json:"display_name"`
	OverriddenBy           *string            `json:"overridden_by,omitempty"`
	FilenameHint           *FilenameHint      `json:"filename_hint,omitempty"`
	ProbedAt               *time.Time         `json:"probed_at,omitempty"`
	// Fields is the canonical effective document. FieldSources names the winning layer per key.
	Fields           Canonical         `json:"fields"`
	FieldSources     map[string]string `json:"field_sources,omitempty"`
	IdentityConflict bool              `json:"identity_conflict,omitempty"`
	// FileValues holds container values that differ from the effective value.
	FileValues map[string]any `json:"file_values,omitempty"`
	// FileWritable is the set of keys this container can store.
	FileWritable map[string]bool `json:"file_writable"`
	// Raw is the container tag capture.
	Raw map[string]string `json:"raw,omitempty"`
	// FileSize is the probed byte size.
	FileSize *int64 `json:"file_size,omitempty"`
	// LibraryOnly lists patched keys the container did not store on a file write.
	// They remain in the DB override. Empty on GET and on library-only saves.
	LibraryOnly []string `json:"library_only,omitempty"`
	// FileWritesAllowed is false when the library disables file rewrites.
	FileWritesAllowed bool `json:"file_writes_allowed"`
	// DefaultTarget is the dialog's preselected destination (library or file).
	DefaultTarget PatchTarget `json:"default_target"`
	// JobID is the maintenance run writing the file in the background.
	JobID string `json:"job_id,omitempty"`
}

// TrackEdit changes one elementary stream. Nil fields are left unchanged.
type TrackEdit struct {
	Index    int     `json:"index"`
	Title    *string `json:"title,omitempty"`
	Language *string `json:"language,omitempty"`
	Default  *bool   `json:"default,omitempty"`
	Forced   *bool   `json:"forced,omitempty"`
}

// PatchRequest updates metadata for a file.
type PatchRequest struct {
	Target PatchTarget           `json:"target"`
	Fields map[string]*jsonValue `json:"fields"`
	Tracks []TrackEdit           `json:"tracks,omitempty"`
}

// BulkFailure is one path a bulk metadata edit could not save.
type BulkFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
}

// BulkResult is a partial-success payload for bulk metadata edits.
type BulkResult struct {
	OK     []string      `json:"ok"`
	Failed []BulkFailure `json:"failed"`
}

// jsonValue accepts a scalar, list, or null in PATCH bodies.
type jsonValue struct {
	raw any
}

// UnmarshalJSON decodes patch field values including explicit null.
func (v *jsonValue) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		v.raw = nil

		return nil
	}

	var decoded any
	err := json.Unmarshal(data, &decoded)
	if err != nil {
		return fmt.Errorf("decode patch value: %w", err)
	}

	v.raw = decoded

	return nil
}

// IsNull reports whether the patch value clears the field.
func (v *jsonValue) IsNull() bool {
	return v == nil || v.raw == nil
}

// Value returns the decoded patch value.
func (v *jsonValue) Value() any {
	if v == nil {
		return nil
	}

	return v.raw
}

// Row is a persisted metadata record.
type Row struct {
	LibraryID    string
	RelPath      string
	Original     VideoFields
	Override     StoredOverride
	FileMtime    *time.Time
	FileSize     *int64
	ProbedAt     *time.Time
	OverrideAt   *time.Time
	OverriddenBy *string
	Provider     VideoFields
	ProviderKey  string
	ContainerRaw map[string]string
	Scheme       string
}

const (
	// SearchHitAll is the grouped default result shape.
	SearchHitAll = "all"
	// SearchHitSeries is one row per matching show.
	SearchHitSeries = "series"
	// SearchHitEpisode is one row per matching episode file.
	SearchHitEpisode = "episode"
	// SearchHitFilm is one row per matching film.
	SearchHitFilm = "film"
	// SearchHitFile is one row per matching non-catalog video.
	SearchHitFile = "file"

	// SearchSortRelevance ranks by the weighted score.
	SearchSortRelevance = "relevance"
	// SearchSortTitle sorts by the folded title.
	SearchSortTitle = "title"
	// SearchSortYear sorts by year, newest first.
	SearchSortYear = "year"
	// SearchSortAdded sorts by the first time the file was indexed.
	SearchSortAdded = "added"
	// SearchSortDuration sorts by duration, longest first.
	SearchSortDuration = "duration"

	// SearchFieldTitle is a title or show-name match.
	SearchFieldTitle = "title"
	// SearchFieldEpisodeTitle is an episode-title match.
	SearchFieldEpisodeTitle = "episodeTitle"
	// SearchFieldDescription is an episode-description match.
	SearchFieldDescription = "description"
	// SearchFieldFilename is a filename match.
	SearchFieldFilename = "filename"

	// SearchFileTypeVideo is the only indexed file type until folders join the index.
	SearchFileTypeVideo = "video"
)

// SearchFilters narrows an already token-matched set. Text values are folded.
type SearchFilters struct {
	Genres        []string
	Resolutions   []string
	VideoCodecs   []string
	AudioLangs    []string
	SubtitleLangs []string
	HDR           []string
	Duration      string
	Added         string
	People        []string
	PersonRole    string
	Collections   []string
	Networks      []string
	Studios       []string
	Countries     []string
	Ratings       []string
	RecordedFrom  string
	RecordedTo    string
	Devices       []string
	Meta          []string
	SizeMin       *int64
	SizeMax       *int64
	Watch         string
	Favorite      bool
	UserID        string
	TitleOnly     bool
}

// SearchQuery is the store-level match request. Text and tokens are already folded.
type SearchQuery struct {
	LibraryIDs []string
	Tokens     []string
	Phrases    []string
	Exclude    []string
	Text       string
	YearFrom   *int
	YearTo     *int
	Season     *int
	Episode    *int
	ShowKey    string
	Filters    SearchFilters
}

// SearchMatch is one indexed file that matched, before grouping.
type SearchMatch struct {
	HDR             []string
	SubtitleLangs   []string
	LibraryID       string
	RelPath         string
	DisplayName     string
	ShowTitle       string
	ShowKey         string
	SearchKind      string
	SearchTitle     string
	Score           float64
	EpisodeScore    float64
	Year            *int
	Season          *int
	Episode         *int
	EpisodeTitle    string
	DurationSeconds *float64
	IndexedAt       time.Time
	Snippet         string
}

// SearchOptions selects the result shape. Query is the raw user string.
type SearchOptions struct {
	Query        string
	Kind         string
	Sort         string
	LibrarySlugs []string
	LibraryType  string
	YearFrom     *int
	YearTo       *int
	ShowKey      string
	FileTypes    []string
	Filters      SearchFilters
	Limit        int
	Offset       int
}

// SearchHit is a hydrated search result for the API.
type SearchHit struct {
	Path            string             `json:"path"`
	Title           string             `json:"title"`
	LibrarySlug     string             `json:"librarySlug"`
	LibraryType     access.LibraryType `json:"libraryType"`
	ShowKey         string             `json:"showKey,omitempty"`
	Kind            string             `json:"kind,omitempty"`
	MatchCount      int                `json:"matchCount,omitempty"`
	MatchField      string             `json:"matchField,omitempty"`
	Snippet         string             `json:"snippet,omitempty"`
	MatchedTerms    []string           `json:"matchedTerms,omitempty"`
	FileType        string             `json:"fileType,omitempty"`
	Year            *int               `json:"year,omitempty"`
	Season          *int               `json:"season,omitempty"`
	Episode         *int               `json:"episode,omitempty"`
	DurationSeconds *float64           `json:"durationSeconds,omitempty"`
	PosterURL       string             `json:"posterUrl,omitempty"`
	Watched         *bool              `json:"watched,omitempty"`
	ProgressSeconds *float64           `json:"progressSeconds,omitempty"`
}

// SearchFacetCount is one facet option and how many hits it would return.
type SearchFacetCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// SearchFacets are computed over the query and every filter except their own.
type SearchFacets struct {
	HDR           []SearchFacetCount `json:"hdr,omitempty"`
	SubtitleLangs []SearchFacetCount `json:"subLang,omitempty"`
	Kind          []SearchFacetCount `json:"kind,omitempty"`
	Library       []SearchFacetCount `json:"library,omitempty"`
	LibraryType   []SearchFacetCount `json:"libraryType,omitempty"`
	FileType      []SearchFacetCount `json:"fileType,omitempty"`
}

// SearchPage is one page of grouped hits plus facets for the same query.
type SearchPage struct {
	Hits       []SearchHit
	Total      int
	Facets     SearchFacets
	Suggestion string
}

// ShelfRow identifies an indexed media file for home shelves.
type ShelfRow struct {
	LibraryID string
	RelPath   string
	Title     string
}
