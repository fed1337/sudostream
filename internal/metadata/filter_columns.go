package metadata

import "strings"

// SearchFilterVersion is the denormalized filter-column generation.
// Rows below this version are rebuilt on startup.
const SearchFilterVersion = 2

const (
	personRoleCast = "cast"

	// SearchDurationShort is under 30 minutes.
	SearchDurationShort = "lt30"
	// SearchDurationMedium is 30–60 minutes.
	SearchDurationMedium = "30-60"
	// SearchDurationLong is 60–120 minutes.
	SearchDurationLong = "60-120"
	// SearchDurationFilm is over 2 hours.
	SearchDurationFilm = "gt120"

	// SearchAddedWeek is indexed in the last 7 days.
	SearchAddedWeek = "7d"
	// SearchAddedMonth is indexed in the last 30 days.
	SearchAddedMonth = "30d"
	// SearchAddedQuarter is indexed in the last 90 days.
	SearchAddedQuarter = "90d"
	// SearchAddedYear is indexed in the last year.
	SearchAddedYear = "1y"

	// SearchWatchUnwatched has no progress and is not marked watched.
	SearchWatchUnwatched = "unwatched"
	// SearchWatchProgress has a saved position and is not marked watched.
	SearchWatchProgress = "in_progress"
	// SearchWatchWatched is marked watched.
	SearchWatchWatched = "watched"
)

// FilterColumns is the denormalized slice of effective fields used by search filters.
// Text values are folded so a query and a stored genre compare the same way.
type FilterColumns struct {
	Genres            []string
	Height            *int
	VideoCodec        string
	AudioLanguages    []string
	SubtitleLanguages []string
	HDR               []string
	DurationSeconds   *float64
	People            []string
	Collection        string
	Network           string
	Studios           []string
	Countries         []string
	Rating            string
	RecordedAt        string
	Device            string
}

// FilterColumnsFrom projects a canonical document into search filter columns.
func FilterColumnsFrom(canon Canonical) FilterColumns {
	return FilterColumns{
		Genres:            foldList(canon.Genres),
		Height:            canon.Height,
		VideoCodec:        FoldSearchText(stringValue(canon.VideoCodec)),
		AudioLanguages:    foldList(canon.AudioLanguages),
		SubtitleLanguages: subtitleLanguages(canon.Streams),
		HDR:               hdrLabels(canon.Streams),
		DurationSeconds:   canon.DurationSeconds,
		People:            peopleKeys(canon),
		Collection:        FoldSearchText(stringValue(canon.Collection)),
		Network:           FoldSearchText(stringValue(canon.Network)),
		Studios:           foldList(canon.Studios),
		Countries:         foldList(canon.Countries),
		Rating:            FoldSearchText(stringValue(canon.ContentRating)),
		RecordedAt:        strings.TrimSpace(stringValue(canon.RecordedAt)),
		Device:            "",
	}
}

func subtitleLanguages(streams []MediaStream) []string {
	languages := make([]string, 0, len(streams))
	for _, stream := range streams {
		if stream.Type != streamSubtitle {
			continue
		}
		if folded := FoldSearchText(stream.Language); folded != "" {
			languages = append(languages, folded)
		}
	}

	return dedupeStrings(languages)
}

func hdrLabels(streams []MediaStream) []string {
	labels := make([]string, 0, len(streams))
	for _, stream := range streams {
		if stream.Type != streamVideo || stream.HDR == "" {
			continue
		}
		labels = append(labels, stream.HDR)
	}

	return dedupeStrings(labels)
}

func peopleKeys(canon Canonical) []string {
	keys := make([]string, 0, len(canon.Cast))
	for _, person := range canon.Cast {
		if key := personKey(personRoleCast, person.Name); key != "" {
			keys = append(keys, key)
		}
	}
	for _, person := range canon.Crew {
		role := person.Job
		if role == "" {
			role = "crew"
		}
		if key := personKey(role, person.Name); key != "" {
			keys = append(keys, key)
		}
	}

	return dedupeStrings(keys)
}

func personKey(role, name string) string {
	folded := FoldSearchText(name)
	if folded == "" {
		return ""
	}

	return FoldSearchText(role) + ":" + folded
}

func foldList(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		folded := FoldSearchText(value)
		if folded != "" {
			out = append(out, folded)
		}
	}
	if len(out) == 0 {
		return []string{}
	}

	return dedupeStrings(out)
}

func stringValue(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}
