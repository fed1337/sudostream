package metadata

// Alias tables are ffprobe keys (already lowercased). Native Matroska target
// levels and MP4 freeform atoms are read by a later slice.
//
//nolint:gochecknoglobals,goconst // static scheme tables use canonical key names
var (
	genericAliases = []tagAlias{
		{Canon: "title", Kind: aliasText, Keys: []string{"title"}},
		{Canon: "sort_title", Kind: aliasText, Keys: []string{"sort_name", "sort_title"}},
		{Canon: "original_title", Kind: aliasText, Keys: []string{"original_title"}},
		{Canon: "show", Kind: aliasText, Keys: []string{"show", "series", "tvshow"}},
		{Canon: "episode_title", Kind: aliasText, Keys: []string{"episode_title"}},
		{Canon: "description", Kind: aliasText, Keys: []string{"description"}},
		{Canon: "synopsis", Kind: aliasText, Keys: []string{"synopsis", "summary"}},
		{Canon: "comment", Kind: aliasText, Keys: []string{"comment"}},
		{Canon: "season", Kind: aliasInt, Keys: []string{"season_number", "season"}},
		{Canon: "episode", Kind: aliasInt, Keys: []string{"episode_sort", "episode"}},
		{Canon: "network", Kind: aliasText, Keys: []string{"network"}},
		{Canon: "collection", Kind: aliasText, Keys: []string{"grouping"}},
		{Canon: "genres", Kind: aliasList, Keys: []string{"genre"}},
		{Canon: "keywords", Kind: aliasList, Keys: []string{"keywords", "tags"}},
		{Canon: "studios", Kind: aliasList, Keys: []string{"studio", "publisher"}},
		{Canon: "composer", Kind: aliasText, Keys: []string{"composer"}},
		{Canon: "original_language", Kind: aliasText, Keys: []string{"language", "lang"}},
		{Canon: "countries", Kind: aliasList, Keys: []string{"country"}},
		{Canon: "content_rating", Kind: aliasText, Keys: []string{"content_rating"}},
		{Canon: "copyright", Kind: aliasText, Keys: []string{"copyright"}},
		{Canon: "release_date", Kind: aliasDate, Keys: []string{"release_date", "date"}},
		{Canon: "year", Kind: aliasYear, Keys: []string{"year"}},
		{Canon: "cast", Kind: aliasList, Keys: []string{"actor", "actors"}},
		{Canon: "crew.director", Kind: aliasList, Keys: []string{"director"}},
		{Canon: "crew.writer", Kind: aliasList, Keys: []string{"writer"}},
		{Canon: "crew.producer", Kind: aliasList, Keys: []string{"producer"}},
		{Canon: "ids.imdb", Kind: aliasText, Keys: []string{"imdb_id", "imdb"}},
		{Canon: "ids.tmdb", Kind: aliasText, Keys: []string{"tmdb_id", "tmdb"}},
		{Canon: "ids.tvdb", Kind: aliasText, Keys: []string{"tvdb_id", "tvdb"}},
		{Canon: "ids.tvmaze", Kind: aliasText, Keys: []string{"tvmaze_id", "tvmaze"}},
	}

	matroskaAliases = []tagAlias{
		{Canon: "original_title", Kind: aliasText, Keys: []string{"original/title"}},
		{Canon: "tagline", Kind: aliasText, Keys: []string{"subtitle"}},
		{Canon: "release_date", Kind: aliasDate, Keys: []string{"date_released"}},
		{Canon: "content_rating", Kind: aliasText, Keys: []string{"law_rating"}},
		{Canon: "studios", Kind: aliasList, Keys: []string{"production_studio"}},
		{Canon: "media_kind", Kind: aliasText, Keys: []string{"content_type"}},
	}

	mp4Aliases = []tagAlias{
		{Canon: "tagline", Kind: aliasText, Keys: []string{"subtitle"}},
		{Canon: "sort_show", Kind: aliasText, Keys: []string{"sort_show"}},
		{Canon: "media_kind", Kind: aliasText, Keys: []string{"media_type"}},
	}

	quickTimeAliases = []tagAlias{
		{Canon: "title", Kind: aliasText, Keys: []string{"com.apple.quicktime.title"}},
		{Canon: "description", Kind: aliasText, Keys: []string{"com.apple.quicktime.description"}},
		{Canon: "comment", Kind: aliasText, Keys: []string{"com.apple.quicktime.comment"}},
		{Canon: "genres", Kind: aliasList, Keys: []string{"com.apple.quicktime.genre"}},
		{Canon: "keywords", Kind: aliasList, Keys: []string{"com.apple.quicktime.keywords"}},
		{Canon: "crew.director", Kind: aliasList, Keys: []string{"com.apple.quicktime.director"}},
		{Canon: "crew.producer", Kind: aliasList, Keys: []string{"com.apple.quicktime.producer"}},
		{Canon: "copyright", Kind: aliasText, Keys: []string{"com.apple.quicktime.copyright"}},
		{Canon: "recorded_at", Kind: aliasText, Keys: []string{"com.apple.quicktime.creationdate"}},
	}

	aviAliases = []tagAlias{
		{Canon: "title", Kind: aliasText, Keys: []string{"inam"}},
		{Canon: "comment", Kind: aliasText, Keys: []string{"icmt"}},
		{Canon: "genres", Kind: aliasList, Keys: []string{"ignr"}},
		{Canon: "release_date", Kind: aliasDate, Keys: []string{"icrd"}},
		{Canon: "copyright", Kind: aliasText, Keys: []string{"icop"}},
	}

	oggAliases = []tagAlias{
		{Canon: "studios", Kind: aliasList, Keys: []string{"organization"}},
	}

	asfAliases = []tagAlias{
		{Canon: "genres", Kind: aliasList, Keys: []string{"wm/genre"}},
		{Canon: "year", Kind: aliasYear, Keys: []string{"wm/year"}},
	}

	mpegtsAliases = []tagAlias{
		{Canon: "network", Kind: aliasText, Keys: []string{"service_name"}},
	}
)
