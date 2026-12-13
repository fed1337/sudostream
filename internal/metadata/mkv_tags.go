package metadata

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const mkvRewriteSlack = 1 << 20

// mkvManagedTags lists SimpleTag names written from VideoFields, per target level.
// Other names (and localized values) already in the file are carried over.
//
//nolint:gochecknoglobals,goconst // static tag table; keys are Matroska SimpleTag names
var mkvManagedTags = map[int]map[string]bool{
	mkvTargetCollection: {"TITLE": true},
	mkvTargetSeason:     {"PART_NUMBER": true},
	mkvTargetEpisode: {
		"TITLE": true, "PART_NUMBER": true, "ORIGINAL": true, "SORT_NAME": true, "SORT_TITLE": true,
		"ORIGINAL_TITLE": true, "EPISODE_TITLE": true, "SHOW": true, "SERIES": true, "TVSHOW": true,
		"SEASON": true, "SEASON_NUMBER": true, "EPISODE": true, "EPISODE_SORT": true,
		"ACTOR": true, "ACTORS": true, "DIRECTOR": true, "WRITTEN_BY": true, "WRITER": true,
		"SCREENPLAY_BY": true, "PRODUCER": true, "GENRE": true, "DESCRIPTION": true,
		"DATE_RELEASED": true, "DATE": true, "YEAR": true, "RELEASE_DATE": true, "COMPOSER": true,
		"LAW_RATING": true, "CONTENT_RATING": true, "PRODUCTION_STUDIO": true, "STUDIO": true,
		"PUBLISHER": true, "LANGUAGE": true, "COUNTRY": true, "IMDB": true, "IMDB_ID": true,
		"TMDB": true, "TMDB_ID": true,
	},
}

// WriteMKVTags edits a Matroska file in place with mkvpropedit. A nil fields
// leaves global tags alone. Levels, repeated actors, nested characters, and
// tags this writer does not manage survive the edit.
func WriteMKVTags(ctx context.Context, absPath string, fields *VideoFields, tracks []TrackEdit) error {
	args := mkvTrackArgs(tracks)
	if fields == nil && len(args) == 0 {
		return nil
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("%w: stat source: %w", ErrFileWriteFailed, err)
	}
	err = checkRewriteSpace(filepath.Dir(absPath), mkvRewriteSlack)
	if err != nil {
		return err
	}
	if fields != nil {
		tagArgs, cleanup, tagErr := mkvTagArgs(absPath, *fields)
		defer cleanup()
		if tagErr != nil {
			return tagErr
		}
		args = append(tagArgs, args...)
	}

	// #nosec G204 -- absPath is mediafs-resolved; args are built by this package.
	output, err := exec.CommandContext(ctx, "mkvpropedit", append([]string{absPath}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf(
			"%w: mkvpropedit %s: %s",
			ErrFileWriteFailed,
			filepath.Base(absPath),
			strings.TrimSpace(string(output)),
		)
	}

	return bumpMtime(absPath, info.ModTime())
}

// bumpMtime moves mtime past before so caches keyed on mtime seconds (HLS,
// posters, stored probes) miss after an in-place edit.
func bumpMtime(absPath string, before time.Time) error {
	info, err := os.Stat(absPath)
	if err != nil {
		return fmt.Errorf("%w: stat edited file: %w", ErrFileWriteFailed, err)
	}
	if info.ModTime().Unix() > before.Unix() {
		return nil
	}
	mtime := time.Unix(before.Unix()+1, 0)
	err = os.Chtimes(absPath, mtime, mtime)
	if err != nil {
		return fmt.Errorf("%w: update edit timestamp: %w", ErrFileWriteFailed, err)
	}

	return nil
}

func mkvTagArgs(absPath string, fields VideoFields) ([]string, func(), error) {
	noop := func() {}
	// #nosec G304 -- absPath is a mediafs-resolved media file.
	file, err := os.Open(absPath)
	if err != nil {
		return nil, noop, fmt.Errorf("%w: open source: %w", ErrFileWriteFailed, err)
	}
	existing, err := readMKVGlobalTags(file)
	_ = file.Close()
	if err != nil {
		return nil, noop, fmt.Errorf("%w: %w", ErrFileWriteFailed, err)
	}

	body := mkvTagsXML(fields, existing)
	if body == "" {
		return []string{"--tags", "global:"}, noop, nil
	}
	temp, err := os.CreateTemp("", "sudostream-tags-*.xml")
	if err != nil {
		return nil, noop, fmt.Errorf("%w: create tag file: %w", ErrFileWriteFailed, err)
	}
	tempPath := temp.Name()
	cleanup := func() { _ = os.Remove(tempPath) }
	_, err = temp.WriteString(body)
	closeErr := temp.Close()
	if err != nil {
		return nil, cleanup, fmt.Errorf("%w: write tag file: %w", ErrFileWriteFailed, err)
	}
	if closeErr != nil {
		return nil, cleanup, fmt.Errorf("%w: close tag file: %w", ErrFileWriteFailed, closeErr)
	}

	return []string{"--tags", "global:" + tempPath}, cleanup, nil
}

// mkvTrackArgs maps stream edits to mkvpropedit track header edits. Matroska
// tracks are 1-based in file order, which is ffprobe stream order.
func mkvTrackArgs(edits []TrackEdit) []string {
	var args []string
	for _, edit := range edits {
		var sets []string
		if edit.Title != nil {
			if title := strings.TrimSpace(*edit.Title); title != "" {
				sets = append(sets, "--set", "name="+title)
			} else {
				sets = append(sets, "--delete", "name")
			}
		}
		if edit.Language != nil {
			language := strings.TrimSpace(*edit.Language)
			if language == "" {
				language = "und"
			}
			sets = append(sets, "--set", "language="+language)
		}
		if edit.Default != nil {
			sets = append(sets, "--set", "flag-default="+mkvFlag(*edit.Default))
		}
		if edit.Forced != nil {
			sets = append(sets, "--set", "flag-forced="+mkvFlag(*edit.Forced))
		}
		if len(sets) > 0 {
			args = append(args, "--edit", "track:"+strconv.Itoa(edit.Index+1))
			args = append(args, sets...)
		}
	}

	return args
}

func mkvFlag(on bool) string {
	if on {
		return "1"
	}

	return "0"
}

func mkvpropeditAvailable() bool {
	_, err := exec.LookPath("mkvpropedit")

	return err == nil
}

// mkvTagsXML is the mkvpropedit global tag document for fields plus the
// existing tags it does not manage.
func mkvTagsXML(fields VideoFields, existing []mkvTag) string {
	var levels []string
	if title := mkvCollectionTitle(fields); title != "" {
		levels = append(levels, mkvTagBlock(mkvTargetCollection, mkvSimpleXML("TITLE", title)))
	}
	if fields.Season != nil {
		levels = append(levels, mkvTagBlock(mkvTargetSeason, mkvSimpleXML("PART_NUMBER", intTagValue(fields.Season))))
	}
	episode := mkvEpisodeBody(fields) + mkvDetailsXML(fields)
	if episode != "" {
		levels = append(levels, mkvTagBlock(mkvTargetEpisode, episode))
	}
	levels = append(levels, mkvKeptTags(existing)...)
	if len(levels) == 0 {
		return ""
	}

	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<Tags>\n" + strings.Join(levels, "") + "</Tags>\n"
}

func mkvKeptTags(existing []mkvTag) []string {
	var blocks []string
	for _, tag := range existing {
		managed := mkvManagedTags[int(tag.target)]
		var body strings.Builder
		for _, item := range tag.items {
			if managed[strings.ToUpper(strings.TrimSpace(item.name))] && mkvPrimaryLang(item.lang) {
				continue
			}
			body.WriteString(mkvItemXML(item))
		}
		if body.Len() > 0 {
			blocks = append(blocks, mkvTagBlock(int(tag.target), body.String()))
		}
	}

	return blocks
}

func mkvCollectionTitle(fields VideoFields) string {
	if fields.Season != nil || fields.Episode != nil {
		return stringTagValue(fields.Show)
	}
	if collection := stringTagValue(fields.Collection); collection != "" {
		return collection
	}

	return stringTagValue(fields.Show)
}

func mkvEpisodeBody(fields VideoFields) string {
	var body strings.Builder
	title := stringTagValue(fields.EpisodeTitle)
	if title == "" {
		title = stringTagValue(fields.Title)
	}
	if title != "" {
		var sort []mkvSimple
		if sortTitle := stringTagValue(fields.SortTitle); sortTitle != "" {
			sort = append(sort, mkvSimple{name: "SORT_WITH", value: sortTitle})
		}
		body.WriteString(mkvItemXML(mkvSimple{name: "TITLE", value: title, children: sort}))
	}
	if original := stringTagValue(fields.OriginalTitle); original != "" {
		body.WriteString(mkvItemXML(mkvSimple{
			name:     "ORIGINAL",
			children: []mkvSimple{{name: "TITLE", value: original}},
		}))
	}
	if fields.Episode != nil {
		body.WriteString(mkvSimpleXML("PART_NUMBER", intTagValue(fields.Episode)))
	}
	body.WriteString(mkvPeopleXML(fields))

	return body.String()
}

func mkvDetailsXML(fields VideoFields) string {
	var body strings.Builder
	for _, genre := range fields.Genres {
		if genre = strings.TrimSpace(genre); genre != "" {
			body.WriteString(mkvSimpleXML("GENRE", genre))
		}
	}
	date := stringTagValue(fields.ReleaseDate)
	if date == "" {
		date = intTagValue(fields.Year)
	}
	for _, pair := range [][2]string{
		{"DESCRIPTION", stringTagValue(fields.Description)},
		{"DATE_RELEASED", date},
		{"COMPOSER", stringTagValue(fields.Composer)},
		{"LAW_RATING", stringTagValue(fields.ContentRating)},
		{"PRODUCTION_STUDIO", stringTagValue(fields.Studio)},
		{"LANGUAGE", stringTagValue(fields.Language)},
		{"COUNTRY", stringTagValue(fields.Country)},
		{"IMDB", stringTagValue(fields.IMDBID)},
		{"TMDB", stringTagValue(fields.TMDBID)},
	} {
		if pair[1] != "" {
			body.WriteString(mkvSimpleXML(pair[0], pair[1]))
		}
	}

	return body.String()
}

func mkvPeopleXML(fields VideoFields) string {
	var body strings.Builder
	people := fields.Cast
	if len(people) == 0 {
		for _, name := range fields.Actors {
			people = append(people, Person{Name: name})
		}
	}
	for _, person := range people {
		if strings.TrimSpace(person.Name) == "" {
			continue
		}
		body.WriteString(mkvActorXML(person))
	}
	for _, name := range crewOrNames(fields.Crew, jobDirector, fields.Directors) {
		body.WriteString(mkvSimpleXML("DIRECTOR", name))
	}
	for _, name := range crewOrNames(fields.Crew, jobWriter, fields.Writers) {
		body.WriteString(mkvSimpleXML("WRITTEN_BY", name))
	}
	for _, name := range crewOrNames(fields.Crew, jobProducer, fields.Producers) {
		body.WriteString(mkvSimpleXML("PRODUCER", name))
	}

	return body.String()
}

func crewOrNames(crew []Person, job string, names []string) []string {
	fromCrew := crewNames(crew, job)
	if len(fromCrew) > 0 {
		return fromCrew
	}

	return names
}

func mkvActorXML(person Person) string {
	actor := mkvSimple{name: "ACTOR", value: strings.TrimSpace(person.Name)}
	if character := strings.TrimSpace(person.Character); character != "" {
		actor.children = []mkvSimple{{name: "CHARACTER", value: character}}
	}

	return mkvItemXML(actor)
}

func mkvTagBlock(target int, body string) string {
	return fmt.Sprintf("<Tag><Targets><TargetTypeValue>%d</TargetTypeValue></Targets>%s</Tag>\n", target, body)
}

func mkvSimpleXML(name, value string) string {
	return mkvItemXML(mkvSimple{name: name, value: value})
}

func mkvItemXML(item mkvSimple) string {
	var out strings.Builder
	out.WriteString("<Simple><Name>")
	_ = xml.EscapeText(&out, []byte(item.name))
	out.WriteString("</Name><String>")
	_ = xml.EscapeText(&out, []byte(item.value))
	out.WriteString("</String>")
	if lang := strings.TrimSpace(item.lang); lang != "" {
		out.WriteString("<TagLanguage>")
		_ = xml.EscapeText(&out, []byte(lang))
		out.WriteString("</TagLanguage>")
	}
	for _, child := range item.children {
		out.WriteString(mkvItemXML(child))
	}
	out.WriteString("</Simple>")

	return out.String()
}
