package metadata

import (
	"slices"
	"strings"
	"unicode"
)

const (
	// SchemeMatroska is Matroska and WebM.
	SchemeMatroska = "matroska"
	// SchemeMP4 is the iTunes ilst set (mp4, m4v).
	SchemeMP4 = "mp4"
	// SchemeQuickTime is QuickTime mdta keys.
	SchemeQuickTime = "quicktime"
	// SchemeAVI is RIFF INFO.
	SchemeAVI = "avi"
	// SchemeOgg is Vorbis comments.
	SchemeOgg = "ogg"
	// SchemeASF is ASF / WMV.
	SchemeASF = "asf"
	// SchemeMPEGTS is MPEG-TS / M2TS.
	SchemeMPEGTS = "mpegts"
	// SchemeGeneric is the shared ffprobe alias set.
	SchemeGeneric = "generic"

	aliasText = "text"
	aliasInt  = "int"
	aliasList = "list"
	aliasDate = "date"
	aliasYear = "year"
)

type tagAlias struct {
	Canon string
	Kind  string
	Keys  []string
}

// SchemeFromFormat maps an ffprobe format_name to a scheme adapter.
func SchemeFromFormat(formatName string) string {
	name := strings.ToLower(formatName)
	switch {
	case strings.Contains(name, "matroska"), strings.Contains(name, "webm"):
		return SchemeMatroska
	case strings.Contains(name, "avi"):
		return SchemeAVI
	case strings.Contains(name, "ogg"):
		return SchemeOgg
	case strings.Contains(name, "asf"):
		return SchemeASF
	case strings.Contains(name, "mpegts"):
		return SchemeMPEGTS
	case strings.Contains(name, "mp4"), strings.Contains(name, "m4v"), strings.Contains(name, "mov"):
		return SchemeMP4
	default:
		return SchemeGeneric
	}
}

// AdaptTags maps one container's ffprobe tags into canonical fields.
// Comment is not description. Joined lists split on comma, semicolon, pipe,
// and a spaced slash only.
func AdaptTags(scheme string, tags map[string]string) Canonical {
	normalized := normalizeTagKeys(tags)
	canon := Canonical{SchemaVersion: canonicalSchemaVersion}
	applyAliases(&canon, aliasesFor(scheme), normalized)
	applyEpisodeCode(&canon, normalized["episode_id"])
	attachActorCharacter(&canon, normalized["actor/character"])

	return canon
}

// RemapContainer rebuilds v1 fields from stored raw tags without ffprobe.
// Technical values and content hashes stay on the previous probe.
func RemapContainer(scheme string, raw map[string]string, technical VideoFields) VideoFields {
	fields := VideoFromCanonical(AdaptTags(scheme, raw))
	if fields.DurationSeconds == nil {
		fields.DurationSeconds = technical.DurationSeconds
	}
	if fields.Bitrate == nil {
		fields.Bitrate = technical.Bitrate
	}
	if fields.VideoCodec == nil {
		fields.VideoCodec = technical.VideoCodec
	}
	if fields.AudioCodec == nil {
		fields.AudioCodec = technical.AudioCodec
	}
	if fields.Width == nil {
		fields.Width = technical.Width
	}
	if fields.Height == nil {
		fields.Height = technical.Height
	}
	if fields.FrameRate == nil {
		fields.FrameRate = technical.FrameRate
	}
	if fields.AudioChannels == nil {
		fields.AudioChannels = technical.AudioChannels
	}
	if len(fields.AudioLanguages) == 0 {
		fields.AudioLanguages = technical.AudioLanguages
	}
	fields.MovieHash = technical.MovieHash
	fields.Ed2kHash = technical.Ed2kHash
	fields.HashFileSize = technical.HashFileSize
	fields.ProbeScheme = scheme
	fields.ProbeRaw = cloneTagMap(raw)

	return fields
}

func aliasesFor(scheme string) []tagAlias {
	switch scheme {
	case SchemeMPEGTS:
		return mpegtsAliases
	case SchemeASF:
		return append(slices.Clone(asfAliases), genericAliases...)
	case SchemeQuickTime:
		return append(slices.Clone(quickTimeAliases), genericAliases...)
	case SchemeMP4:
		return append(append(slices.Clone(mp4Aliases), quickTimeAliases...), genericAliases...)
	case SchemeAVI:
		return append(slices.Clone(aviAliases), genericAliases...)
	case SchemeOgg:
		return append(slices.Clone(oggAliases), genericAliases...)
	case SchemeMatroska:
		return append(slices.Clone(matroskaAliases), genericAliases...)
	default:
		return genericAliases
	}
}

func applyAliases(canon *Canonical, aliases []tagAlias, tags map[string]string) {
	filled := map[string]struct{}{}
	for _, alias := range aliases {
		if _, ok := filled[alias.Canon]; ok {
			continue
		}
		raw := firstTag(tags, alias.Keys...)
		if raw == "" {
			continue
		}
		assignAlias(canon, alias, raw)
		filled[alias.Canon] = struct{}{}
	}
}

func assignAlias(canon *Canonical, alias tagAlias, raw string) {
	switch alias.Kind {
	case aliasInt:
		if value, ok := parseIntTag(raw); ok {
			assignIntCanon(canon, alias.Canon, value)
		}
	case aliasYear:
		if year, ok := parseYearValue(raw); ok {
			canon.Year = &year
		}
	case aliasDate:
		if normalized := normalizeReleaseDate(raw); normalized != "" {
			canon.ReleaseDate = &normalized
		}
	case aliasList:
		assignList(canon, alias.Canon, splitList(raw))
	default:
		assignText(canon, alias.Canon, raw)
	}
}

func applyEpisodeCode(canon *Canonical, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" || canon.EpisodeCode != nil {
		return
	}
	canon.EpisodeCode = &raw
	if canon.Episode != nil {
		return
	}
	if value, ok := parseIntTag(raw); ok {
		canon.Episode = &value
	}
}

func attachActorCharacter(canon *Canonical, character string) {
	character = strings.TrimSpace(character)
	if character == "" {
		return
	}
	if len(canon.Cast) == 0 {
		canon.Cast = []Person{{Character: character}}

		return
	}
	if canon.Cast[len(canon.Cast)-1].Character == "" {
		canon.Cast[len(canon.Cast)-1].Character = character
	}
}

func firstTag(tags map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(tags[strings.ToLower(key)]); value != "" {
			return value
		}
	}

	return ""
}

func normalizeTagKeys(tags map[string]string) map[string]string {
	type tagged struct {
		base     string
		value    string
		suffixed bool
	}
	items := make([]tagged, 0, len(tags))
	for key, value := range tags {
		base, lang := stripLangSuffix(key)
		items = append(items, tagged{base: base, value: value, suffixed: lang != ""})
	}
	slices.SortStableFunc(items, func(left, right tagged) int {
		if left.suffixed == right.suffixed {
			return strings.Compare(left.base, right.base)
		}
		if left.suffixed {
			return 1
		}

		return -1
	})

	out := make(map[string]string, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.value) == "" {
			continue
		}
		if _, exists := out[item.base]; exists {
			continue
		}
		out[item.base] = strings.TrimSpace(item.value)
	}

	return out
}

func stripLangSuffix(key string) (string, string) {
	key = strings.ToLower(strings.TrimSpace(key))
	dash := strings.LastIndex(key, "-")
	if dash <= 0 || dash == len(key)-1 {
		return key, ""
	}
	suffix := key[dash+1:]
	if len(suffix) != 2 && len(suffix) != 3 {
		return key, ""
	}
	for _, r := range suffix {
		if !unicode.IsLetter(r) {
			return key, ""
		}
	}

	return key[:dash], suffix
}

//nolint:cyclop,funlen,goconst // one case per canonical key
func assignText(canon *Canonical, key, raw string) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return
	}
	switch key {
	case "title":
		canon.Title = &value
	case "sort_title":
		canon.SortTitle = &value
	case "original_title":
		canon.OriginalTitle = &value
	case "tagline":
		canon.Tagline = &value
	case "show":
		canon.Show = &value
	case "sort_show":
		canon.SortShow = &value
	case "episode_title":
		canon.EpisodeTitle = &value
	case "episode_code":
		canon.EpisodeCode = &value
	case "network":
		canon.Network = &value
	case "collection":
		canon.Collection = &value
	case "description":
		canon.Description = &value
	case "synopsis":
		canon.Synopsis = &value
	case "comment":
		canon.Comment = &value
	case "media_kind":
		canon.MediaKind = &value
	case "content_rating":
		canon.ContentRating = &value
	case "copyright":
		canon.Copyright = &value
	case "composer":
		canon.Composer = &value
	case "original_language":
		canon.Language = &value
	case "edition":
		canon.Edition = &value
	case "extra_kind":
		canon.ExtraKind = &value
	case "recorded_at":
		canon.RecordedAt = &value
	case "ids.imdb":
		canon.IDs.IMDB = &value
	case "ids.tmdb":
		canon.IDs.TMDB = &value
	case "ids.tvdb":
		canon.IDs.TVDB = &value
	case "ids.tvmaze":
		canon.IDs.TVMaze = &value
	}
}

//nolint:goconst // int keys match the alias table
func assignIntCanon(canon *Canonical, key string, value int) {
	switch key {
	case "season":
		canon.Season = &value
	case "episode":
		canon.Episode = &value
	case "episode_end":
		canon.EpisodeEnd = &value
	case "part":
		canon.Part = &value
	case "part_total":
		canon.PartTotal = &value
	}
}

//nolint:goconst // list keys match the alias table
func assignList(canon *Canonical, key string, values []string) {
	switch key {
	case "genres":
		canon.Genres = dedupeStrings(values)
	case "keywords":
		canon.Keywords = dedupeStrings(values)
	case "studios":
		canon.Studios = dedupeStrings(values)
	case "countries":
		canon.Countries = dedupeStrings(values)
	case "cast":
		canon.Cast = peopleFromNames(values, "")
	case "crew.director":
		canon.Crew = append(canon.Crew, peopleFromNames(values, jobDirector)...)
	case "crew.writer":
		canon.Crew = append(canon.Crew, peopleFromNames(values, jobWriter)...)
	case "crew.producer":
		canon.Crew = append(canon.Crew, peopleFromNames(values, jobProducer)...)
	}
}
