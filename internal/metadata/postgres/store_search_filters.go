package postgres

import (
	"strings"
	"sudoStream/internal/metadata"
	"time"

	"gorm.io/gorm"
)

func applyTitleMatch(base *gorm.DB, tokens []string) *gorm.DB {
	for _, token := range tokens {
		pattern := "%" + metadata.EscapeILIKEToken(token) + "%"
		base = base.Where("search_title ILIKE ? ESCAPE '\\'", pattern)
	}

	return base
}

func applySearchFilters(base *gorm.DB, filters metadata.SearchFilters) *gorm.DB {
	base = whereTextOverlap(base, "filter_genres", filters.Genres)
	base = whereTextOverlap(base, "filter_audio_languages", filters.AudioLangs)
	base = whereTextOverlap(base, "filter_subtitle_languages", filters.SubtitleLangs)
	base = whereTextOverlap(base, "filter_hdr", filters.HDR)
	base = whereTextOverlap(base, "filter_studios", filters.Studios)
	base = whereTextOverlap(base, "filter_countries", filters.Countries)
	base = whereIn(base, "filter_video_codec", filters.VideoCodecs)
	base = whereIn(base, "filter_collection", filters.Collections)
	base = whereIn(base, "filter_network", filters.Networks)
	base = whereIn(base, "filter_rating", filters.Ratings)
	base = whereIn(base, "filter_device", filters.Devices)
	base = whereResolutions(base, filters.Resolutions)
	base = whereDuration(base, filters.Duration)
	base = whereAdded(base, filters.Added)
	base = wherePeople(base, filters.People, filters.PersonRole)
	base = whereRecorded(base, filters.RecordedFrom, filters.RecordedTo)
	base = whereSize(base, filters.SizeMin, filters.SizeMax)
	base = whereMeta(base, filters.Meta)
	base = whereWatch(base, filters.Watch, filters.UserID)

	return whereFavorite(base, filters.Favorite, filters.UserID)
}

func whereTextOverlap(base *gorm.DB, column string, values []string) *gorm.DB {
	if len(values) == 0 {
		return base
	}
	expr := textArrayExpr(values)

	return base.Where(column+" && "+expr.SQL, expr.Vars...)
}

func whereIn(base *gorm.DB, column string, values []string) *gorm.DB {
	if len(values) == 0 {
		return base
	}

	return base.Where(column+" IN ?", values)
}

func whereResolutions(base *gorm.DB, values []string) *gorm.DB {
	clauses := make([]string, 0, len(values))
	for _, value := range values {
		switch value {
		case "sd":
			clauses = append(clauses, "(filter_height IS NOT NULL AND filter_height < 720)")
		case "720p":
			clauses = append(clauses, "(filter_height >= 720 AND filter_height < 1080)")
		case "1080p":
			clauses = append(clauses, "(filter_height >= 1080 AND filter_height < 2160)")
		case "4k":
			clauses = append(clauses, "(filter_height >= 2160)")
		}
	}
	if len(clauses) == 0 {
		return base
	}

	return base.Where("(" + strings.Join(clauses, " OR ") + ")")
}

func whereDuration(base *gorm.DB, bucket string) *gorm.DB {
	switch bucket {
	case metadata.SearchDurationShort:
		return base.Where("filter_duration_seconds IS NOT NULL AND filter_duration_seconds < ?", durationHalfHour)
	case metadata.SearchDurationMedium:
		return base.Where(
			"filter_duration_seconds >= ? AND filter_duration_seconds < ?",
			durationHalfHour, durationHour,
		)
	case metadata.SearchDurationLong:
		return base.Where(
			"filter_duration_seconds >= ? AND filter_duration_seconds < ?",
			durationHour, durationTwoHours,
		)
	case metadata.SearchDurationFilm:
		return base.Where("filter_duration_seconds >= ?", durationTwoHours)
	default:
		return base
	}
}

func whereAdded(base *gorm.DB, window string) *gorm.DB {
	days := addedWindowDays(window)
	if days == 0 {
		return base
	}

	return base.Where("indexed_at >= ?", time.Now().AddDate(0, 0, -days))
}

func addedWindowDays(window string) int {
	switch window {
	case metadata.SearchAddedWeek:
		return addedWeek
	case metadata.SearchAddedMonth:
		return addedMonth
	case metadata.SearchAddedQuarter:
		return addedQuarter
	case metadata.SearchAddedYear:
		return addedYear
	default:
		return 0
	}
}

func wherePeople(base *gorm.DB, people []string, role string) *gorm.DB {
	if len(people) == 0 {
		return base
	}
	if role != "" {
		keys := make([]string, len(people))
		foldedRole := metadata.FoldSearchText(role)
		for i, person := range people {
			keys[i] = foldedRole + ":" + person
		}

		return whereTextOverlap(base, "filter_people", keys)
	}
	for _, person := range people {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(person)
		base = base.Where(
			`EXISTS (
				SELECT 1 FROM unnest(filter_people) AS entry
				WHERE entry LIKE '%:' || ? ESCAPE '\'
			)`,
			escaped,
		)
	}

	return base
}

func whereRecorded(base *gorm.DB, from, to string) *gorm.DB {
	if from != "" {
		base = base.Where("filter_recorded_at <> '' AND filter_recorded_at >= ?", from)
	}
	if to != "" {
		base = base.Where("filter_recorded_at <> '' AND filter_recorded_at <= ?", to)
	}

	return base
}

func whereSize(base *gorm.DB, minSize, maxSize *int64) *gorm.DB {
	if minSize != nil {
		base = base.Where("file_size >= ?", *minSize)
	}
	if maxSize != nil {
		base = base.Where("file_size <= ?", *maxSize)
	}

	return base
}

func whereMeta(base *gorm.DB, statuses []string) *gorm.DB {
	clauses := make([]string, 0, len(statuses))
	for _, status := range statuses {
		if clause := metaClause(status); clause != "" {
			clauses = append(clauses, clause)
		}
	}
	if len(clauses) == 0 {
		return base
	}

	return base.Where("(" + strings.Join(clauses, " OR ") + ")")
}

func metaClause(status string) string {
	switch status {
	case "missing_title":
		return "COALESCE(effective_fields->>'title', '') = ''"
	case "missing_year":
		return "catalog_year IS NULL"
	case "missing_episode":
		return "search_kind = 'series_episode' AND catalog_season IS NULL"
	case columnIdentityConflict:
		return columnIdentityConflict
	case "no_ids":
		return noExternalIDsSQL
	case "edited":
		return `EXISTS (
			SELECT 1 FROM jsonb_each_text(field_sources) AS src
			WHERE src.value LIKE 'user%'
		)`
	case "nfo":
		return `EXISTS (
			SELECT 1 FROM jsonb_each_text(field_sources) AS src
			WHERE src.value LIKE 'sidecar:nfo%'
		)`
	default:
		return ""
	}
}

func whereWatch(base *gorm.DB, watch, userID string) *gorm.DB {
	if watch == "" || userID == "" {
		return base
	}
	switch watch {
	case metadata.SearchWatchWatched:
		return base.Where(watchExistsSQL+" AND watch_state.watched)", userID)
	case metadata.SearchWatchProgress:
		return base.Where(
			watchExistsSQL+" AND NOT watch_state.watched AND watch_state.position_seconds > 0)",
			userID,
		)
	case metadata.SearchWatchUnwatched:
		return base.Where(`NOT EXISTS (
			SELECT 1 FROM watch_state
			WHERE watch_state.user_id = ?
			  AND watch_state.library_id = media_metadata.library_id
			  AND watch_state.rel_path = media_metadata.rel_path
			  AND (watch_state.watched OR watch_state.position_seconds > 0)
		)`, userID)
	default:
		return base
	}
}

func whereFavorite(base *gorm.DB, favorite bool, userID string) *gorm.DB {
	if !favorite || userID == "" {
		return base
	}

	return base.Where(`EXISTS (
		SELECT 1 FROM favorites
		WHERE favorites.user_id = ?
		  AND favorites.library_id = media_metadata.library_id
		  AND favorites.rel_path = media_metadata.rel_path
	)`, userID)
}

const (
	durationHalfHour = 1800
	durationHour     = 3600
	durationTwoHours = 7200
	addedWeek        = 7
	addedMonth       = 30
	addedQuarter     = 90
	addedYear        = 365

	watchExistsSQL = `EXISTS (
		SELECT 1 FROM watch_state
		WHERE watch_state.user_id = ?
		  AND watch_state.library_id = media_metadata.library_id
		  AND watch_state.rel_path = media_metadata.rel_path`

	noExternalIDsSQL = `COALESCE(effective_fields #>> '{ids,imdb}', '') = ''
		AND COALESCE(effective_fields #>> '{ids,tmdb}', '') = ''
		AND COALESCE(effective_fields #>> '{ids,tvdb}', '') = ''
		AND COALESCE(effective_fields #>> '{ids,tvmaze}', '') = ''`
)
