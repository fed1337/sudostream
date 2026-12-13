package metadata

import "strings"

const canonicalSchemaVersion = 2

// Person is one cast or crew entry in the canonical model.
type Person struct {
	Name      string `json:"name,omitempty"`
	Character string `json:"character,omitempty"`
	Order     *int   `json:"order,omitempty"`
	Job       string `json:"job,omitempty"`
}

// ExternalIDs holds provider identifiers. TMDb values keep the movie/ or tv/ prefix.
type ExternalIDs struct {
	IMDB   *string `json:"imdb,omitempty"`
	TMDB   *string `json:"tmdb,omitempty"`
	TVDB   *string `json:"tvdb,omitempty"`
	TVMaze *string `json:"tvmaze,omitempty"`
}

// Canonical is schema version 2: one key per concept.
// Year is kept when a file tag states it explicitly; otherwise it is derived from ReleaseDate.
//
//nolint:tagliatelle // Canonical JSON stays snake_case, matching the metadata API.
type Canonical struct {
	SchemaVersion    int            `json:"schema_version,omitempty"`
	Title            *string        `json:"title,omitempty"`
	SortTitle        *string        `json:"sort_title,omitempty"`
	OriginalTitle    *string        `json:"original_title,omitempty"`
	Tagline          *string        `json:"tagline,omitempty"`
	Show             *string        `json:"show,omitempty"`
	SortShow         *string        `json:"sort_show,omitempty"`
	Season           *int           `json:"season,omitempty"`
	Episode          *int           `json:"episode,omitempty"`
	EpisodeEnd       *int           `json:"episode_end,omitempty"`
	AbsoluteEpisode  *int           `json:"absolute_episode,omitempty"`
	EpisodeCode      *string        `json:"episode_code,omitempty"`
	EpisodeTitle     *string        `json:"episode_title,omitempty"`
	AirDate          *string        `json:"air_date,omitempty"`
	Network          *string        `json:"network,omitempty"`
	Part             *int           `json:"part,omitempty"`
	PartTotal        *int           `json:"part_total,omitempty"`
	Edition          *string        `json:"edition,omitempty"`
	ExtraKind        *string        `json:"extra_kind,omitempty"`
	MediaKind        *string        `json:"media_kind,omitempty"`
	Collection       *string        `json:"collection,omitempty"`
	Description      *string        `json:"description,omitempty"`
	Synopsis         *string        `json:"synopsis,omitempty"`
	Comment          *string        `json:"comment,omitempty"`
	Genres           []string       `json:"genres,omitempty"`
	Keywords         []string       `json:"keywords,omitempty"`
	ReleaseDate      *string        `json:"release_date,omitempty"`
	RecordedAt       *string        `json:"recorded_at,omitempty"`
	Year             *int           `json:"year,omitempty"`
	Cast             []Person       `json:"cast,omitempty"`
	Crew             []Person       `json:"crew,omitempty"`
	Studios          []string       `json:"studios,omitempty"`
	Countries        []string       `json:"countries,omitempty"`
	Composer         *string        `json:"composer,omitempty"`
	Language         *string        `json:"original_language,omitempty"`
	ContentRating    *string        `json:"content_rating,omitempty"`
	Copyright        *string        `json:"copyright,omitempty"`
	IDs              ExternalIDs    `json:"ids"`
	DurationSeconds  *float64       `json:"duration_seconds,omitempty"`
	Bitrate          *int64         `json:"bitrate,omitempty"`
	VideoCodec       *string        `json:"video_codec,omitempty"`
	AudioCodec       *string        `json:"audio_codec,omitempty"`
	Width            *int           `json:"width,omitempty"`
	Height           *int           `json:"height,omitempty"`
	FrameRate        *string        `json:"frame_rate,omitempty"`
	AudioChannels    *int           `json:"audio_channels,omitempty"`
	AudioLanguages   []string       `json:"audio_languages,omitempty"`
	PixFmt           *string        `json:"pix_fmt,omitempty"`
	ColorTransfer    *string        `json:"color_transfer,omitempty"`
	ColorPrimaries   *string        `json:"color_primaries,omitempty"`
	ColorSpace       *string        `json:"color_space,omitempty"`
	VideoStreamCount *int           `json:"video_stream_count,omitempty"`
	ContainerStart   *float64       `json:"container_start,omitempty"`
	Streams          []MediaStream  `json:"streams,omitempty"`
	Chapters         []MediaChapter `json:"chapters,omitempty"`
	MovieHash        *string        `json:"movie_hash,omitempty"`
	Ed2kHash         *string        `json:"ed2k_hash,omitempty"`
	HashFileSize     *int64         `json:"hash_file_size,omitempty"`
}

// CanonicalFromVideo projects the v1 document into canonical keys.
func CanonicalFromVideo(fields VideoFields) Canonical {
	canon := Canonical{SchemaVersion: canonicalSchemaVersion}
	canon.Title = fields.Title
	canon.SortTitle = fields.SortTitle
	canon.OriginalTitle = fields.OriginalTitle
	canon.EpisodeTitle = fields.EpisodeTitle
	canon.Show = fields.Show
	canon.Season = fields.Season
	canon.Episode = fields.Episode
	canon.ReleaseDate = fields.ReleaseDate
	canon.Year = fields.Year
	canon.Description = fields.Description
	canon.Genres = dedupeStrings(fields.Genres)
	canon.Keywords = dedupeStrings(fields.Tags)
	canon.Collection = fields.Collection
	if len(fields.Cast) > 0 {
		canon.Cast = clonePeople(fields.Cast)
	} else {
		canon.Cast = peopleFromNames(fields.Actors, "")
	}
	if len(fields.Crew) > 0 {
		canon.Crew = clonePeople(fields.Crew)
	} else {
		canon.Crew = crewFromRoles(fields)
	}
	if fields.Studio != nil && strings.TrimSpace(*fields.Studio) != "" {
		canon.Studios = []string{strings.TrimSpace(*fields.Studio)}
	}
	if fields.Country != nil && strings.TrimSpace(*fields.Country) != "" {
		canon.Countries = []string{strings.TrimSpace(*fields.Country)}
	}
	canon.Composer = fields.Composer
	canon.Language = fields.Language
	canon.ContentRating = fields.ContentRating
	canon.IDs = ExternalIDs{
		IMDB:   fields.IMDBID,
		TMDB:   fields.TMDBID,
		TVDB:   fields.TVDBID,
		TVMaze: fields.TvmazeID,
	}
	copyProbeCanonical(&canon, fields)
	canon.MovieHash = fields.MovieHash
	canon.Ed2kHash = fields.Ed2kHash
	canon.HashFileSize = fields.HashFileSize

	return canon
}

func copyProbeCanonical(canon *Canonical, fields VideoFields) {
	canon.DurationSeconds = fields.DurationSeconds
	canon.Bitrate = fields.Bitrate
	canon.VideoCodec = fields.VideoCodec
	canon.AudioCodec = fields.AudioCodec
	canon.Width = fields.Width
	canon.Height = fields.Height
	canon.FrameRate = fields.FrameRate
	canon.AudioChannels = fields.AudioChannels
	canon.AudioLanguages = dedupeStrings(fields.AudioLanguages)
	canon.PixFmt = fields.PixFmt
	canon.ColorTransfer = fields.ColorTransfer
	canon.ColorPrimaries = fields.ColorPrimaries
	canon.ColorSpace = fields.ColorSpace
	canon.VideoStreamCount = fields.VideoStreamCount
	canon.ContainerStart = fields.ContainerStart
	canon.Streams = cloneStreams(fields.Streams)
	canon.Chapters = cloneChapters(fields.Chapters)
}

// VideoFromCanonical projects canonical keys back to the v1 API document.
// Synopsis fills Description when Description is empty. Comment is not copied.
func VideoFromCanonical(canon Canonical) VideoFields {
	fields := VideoFields{
		Title:            canon.Title,
		SortTitle:        canon.SortTitle,
		OriginalTitle:    canon.OriginalTitle,
		EpisodeTitle:     canon.EpisodeTitle,
		Show:             canon.Show,
		Season:           canon.Season,
		Episode:          canon.Episode,
		ReleaseDate:      canon.ReleaseDate,
		Year:             canon.Year,
		Description:      firstStringPtr(canon.Description, canon.Synopsis),
		Genres:           cloneStringSlice(canon.Genres),
		Tags:             cloneStringSlice(canon.Keywords),
		Actors:           namesOf(canon.Cast),
		Directors:        crewNames(canon.Crew, jobDirector),
		Writers:          crewNames(canon.Crew, jobWriter),
		Producers:        crewNames(canon.Crew, jobProducer),
		Studio:           firstString(canon.Studios),
		Collection:       canon.Collection,
		Cast:             clonePeople(canon.Cast),
		Crew:             clonePeople(canon.Crew),
		Composer:         canon.Composer,
		Language:         canon.Language,
		Country:          firstString(canon.Countries),
		ContentRating:    canon.ContentRating,
		IMDBID:           canon.IDs.IMDB,
		TMDBID:           canon.IDs.TMDB,
		TVDBID:           canon.IDs.TVDB,
		TvmazeID:         canon.IDs.TVMaze,
		DurationSeconds:  canon.DurationSeconds,
		Bitrate:          canon.Bitrate,
		VideoCodec:       canon.VideoCodec,
		AudioCodec:       canon.AudioCodec,
		Width:            canon.Width,
		Height:           canon.Height,
		FrameRate:        canon.FrameRate,
		AudioChannels:    canon.AudioChannels,
		AudioLanguages:   cloneStringSlice(canon.AudioLanguages),
		PixFmt:           canon.PixFmt,
		ColorTransfer:    canon.ColorTransfer,
		ColorPrimaries:   canon.ColorPrimaries,
		ColorSpace:       canon.ColorSpace,
		VideoStreamCount: canon.VideoStreamCount,
		ContainerStart:   canon.ContainerStart,
		Streams:          cloneStreams(canon.Streams),
		Chapters:         cloneChapters(canon.Chapters),
		MovieHash:        canon.MovieHash,
		Ed2kHash:         canon.Ed2kHash,
		HashFileSize:     canon.HashFileSize,
	}
	if fields.Year == nil && fields.ReleaseDate != nil {
		if year, ok := parseYearValue(*fields.ReleaseDate); ok {
			fields.Year = &year
		}
	}

	return fields
}

func firstStringPtr(primary, fallback *string) *string {
	if primary != nil && strings.TrimSpace(*primary) != "" {
		return primary
	}
	if fallback != nil && strings.TrimSpace(*fallback) != "" {
		return fallback
	}

	return nil
}

func firstString(values []string) *string {
	if len(values) == 0 || strings.TrimSpace(values[0]) == "" {
		return nil
	}
	value := strings.TrimSpace(values[0])

	return &value
}

func clonePeople(people []Person) []Person {
	if len(people) == 0 {
		return nil
	}

	return append([]Person(nil), people...)
}

func namesOf(people []Person) []string {
	if len(people) == 0 {
		return nil
	}
	names := make([]string, 0, len(people))
	for _, person := range people {
		if name := strings.TrimSpace(person.Name); name != "" {
			names = append(names, name)
		}
	}

	return dedupeStrings(names)
}

func peopleFromNames(names []string, job string) []Person {
	names = dedupeStrings(names)
	if len(names) == 0 {
		return nil
	}
	people := make([]Person, 0, len(names))
	for _, name := range names {
		people = append(people, Person{Name: name, Job: job})
	}

	return people
}

func crewFromRoles(fields VideoFields) []Person {
	crew := peopleFromNames(fields.Directors, jobDirector)
	crew = append(crew, peopleFromNames(fields.Writers, jobWriter)...)
	crew = append(crew, peopleFromNames(fields.Producers, jobProducer)...)
	if len(crew) == 0 {
		return nil
	}

	return crew
}

func dedupeStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		folded := FoldSearchText(trimmed)
		if folded == "" {
			continue
		}
		if _, ok := seen[folded]; ok {
			continue
		}
		seen[folded] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}

	return out
}

func crewNames(people []Person, job string) []string {
	names := make([]string, 0, len(people))
	for _, person := range people {
		if person.Job != job {
			continue
		}
		if name := strings.TrimSpace(person.Name); name != "" {
			names = append(names, name)
		}
	}

	return dedupeStrings(names)
}
