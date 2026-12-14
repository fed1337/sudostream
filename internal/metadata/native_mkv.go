package metadata

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sudoStream/internal/access"

	"github.com/remko/go-mkvparse"
)

const (
	mkvTargetCollection = 70
	mkvTargetSeason     = 60
	mkvTargetEpisode    = 50
)

type mkvSimple struct {
	name     string
	value    string
	lang     string
	children []mkvSimple
}

type mkvTag struct {
	target int64
	scoped bool
	items  []mkvSimple
}

type mkvTagHandler struct {
	mkvparse.DefaultHandler

	tags  []mkvTag
	tag   mkvTag
	stack []mkvSimple
}

// ReadNativeMKV reads Matroska tags with target levels, repeats, and nesting.
// A file without a Tags element yields empty fields and no error.
func ReadNativeMKV(r io.ReadSeeker) (Canonical, error) {
	tags, err := readMKVGlobalTags(r)
	if err != nil {
		return Canonical{}, err
	}

	return canonicalFromMKVTags(tags), nil
}

// readMKVGlobalTags returns tags not bound to a track, chapter, edition, or attachment.
func readMKVGlobalTags(r io.ReadSeeker) ([]mkvTag, error) {
	var handler mkvTagHandler
	err := mkvparse.ParseSections(r, &handler, mkvparse.TagsElement)
	if err != nil {
		return nil, fmt.Errorf("read matroska tags: %w", err)
	}

	return handler.tags, nil
}

func (handler *mkvTagHandler) HandleMasterBegin(elementID mkvparse.ElementID, _ mkvparse.ElementInfo) (bool, error) {
	if elementID == mkvparse.TagElement {
		handler.tag = mkvTag{target: mkvTargetEpisode}
		handler.stack = nil
	}
	if elementID == mkvparse.SimpleTagElement {
		handler.stack = append(handler.stack, mkvSimple{})
	}

	return true, nil
}

func (handler *mkvTagHandler) HandleMasterEnd(elementID mkvparse.ElementID, _ mkvparse.ElementInfo) error {
	if elementID == mkvparse.SimpleTagElement {
		handler.popSimple()
	}
	if elementID == mkvparse.TagElement && !handler.tag.scoped {
		handler.tags = append(handler.tags, handler.tag)
	}

	return nil
}

func (handler *mkvTagHandler) HandleString(elementID mkvparse.ElementID, value string, _ mkvparse.ElementInfo) error {
	if len(handler.stack) == 0 {
		return nil
	}
	top := &handler.stack[len(handler.stack)-1]
	if elementID == mkvparse.TagNameElement {
		top.name = value
	}
	if elementID == mkvparse.TagStringElement {
		top.value = value
	}
	if elementID == mkvparse.TagLanguageElement {
		top.lang = value
	}

	return nil
}

func (handler *mkvTagHandler) HandleInteger(elementID mkvparse.ElementID, value int64, _ mkvparse.ElementInfo) error {
	if elementID == mkvparse.TargetTypeValueElement {
		handler.tag.target = value
	}
	if elementID == mkvparse.TagTrackUIDElement || elementID == mkvparse.TagChapterUIDElement ||
		elementID == mkvparse.TagAttachmentUIDElement || elementID == mkvparse.TagEditionUIDElement {
		handler.tag.scoped = true
	}

	return nil
}

func (handler *mkvTagHandler) popSimple() {
	if len(handler.stack) == 0 {
		return
	}
	frame := handler.stack[len(handler.stack)-1]
	handler.stack = handler.stack[:len(handler.stack)-1]
	if len(handler.stack) == 0 {
		handler.tag.items = append(handler.tag.items, frame)

		return
	}
	parent := &handler.stack[len(handler.stack)-1]
	parent.children = append(parent.children, frame)
}

func canonicalFromMKVTags(tags []mkvTag) Canonical {
	var canon Canonical
	showLevel := false
	for _, tag := range tags {
		if tag.target == mkvTargetCollection {
			showLevel = true
		}
	}
	for _, tag := range tags {
		if tag.target < mkvTargetEpisode {
			continue
		}
		for _, item := range tag.items {
			applyMKVSimple(&canon, int(tag.target), item, showLevel)
		}
	}

	return canon
}

func applyMKVSimple(canon *Canonical, target int, item mkvSimple, showLevel bool) {
	name := strings.ToUpper(strings.TrimSpace(item.name))
	if applyMKVPerson(canon, name, item) {
		return
	}
	if applyMKVLevel(canon, target, name, item, showLevel) {
		return
	}
	applyMKVText(canon, name, item)
}

//nolint:goconst // SimpleTag names match on-disk Matroska strings
func applyMKVPerson(canon *Canonical, name string, item mkvSimple) bool {
	switch name {
	case "ACTOR":
		person := Person{Name: strings.TrimSpace(item.value), Character: childTag(item, "CHARACTER")}
		if person.Name != "" {
			canon.Cast = append(canon.Cast, person)
		}
	case "DIRECTOR":
		addCrew(canon, item.value, jobDirector)
	case "WRITTEN_BY", "SCREENPLAY_BY":
		addCrew(canon, item.value, jobWriter)
	case "PRODUCER":
		addCrew(canon, item.value, jobProducer)
	case "EXECUTIVE_PRODUCER":
		addCrew(canon, item.value, "executive producer")
	case "COPRODUCER":
		addCrew(canon, item.value, "coproducer")
	default:
		return false
	}

	return true
}

//nolint:goconst // SimpleTag names match on-disk Matroska strings
func applyMKVLevel(canon *Canonical, target int, name string, item mkvSimple, showLevel bool) bool {
	switch name {
	case "TITLE":
		applyMKVTitle(canon, target, item, showLevel)
	case "PART_NUMBER":
		applyMKVPart(canon, target, item.value)
	case "ORIGINAL":
		if title := childTag(item, "TITLE"); title != "" {
			setMKVText(&canon.OriginalTitle, title, item.lang)
		}
	default:
		return false
	}

	return true
}

func applyMKVTitle(canon *Canonical, target int, item mkvSimple, showLevel bool) {
	value := strings.TrimSpace(item.value)
	switch target {
	case mkvTargetCollection:
		setMKVText(&canon.Show, value, item.lang)
		if sort := childTag(item, "SORT_WITH"); sort != "" {
			setMKVText(&canon.SortShow, sort, item.lang)
		}
	case mkvTargetEpisode:
		if showLevel {
			setMKVText(&canon.EpisodeTitle, value, item.lang)
		} else {
			setMKVText(&canon.Title, value, item.lang)
		}
		if sort := childTag(item, "SORT_WITH"); sort != "" {
			setMKVText(&canon.SortTitle, sort, item.lang)
		}
	}
}

func applyMKVPart(canon *Canonical, target int, raw string) {
	value, ok := parseIntTag(raw)
	if !ok {
		return
	}
	switch target {
	case mkvTargetSeason:
		canon.Season = &value
	case mkvTargetEpisode:
		canon.Episode = &value
	}
}

//nolint:goconst // SimpleTag names match on-disk Matroska strings
func applyMKVText(canon *Canonical, name string, item mkvSimple) {
	value := strings.TrimSpace(item.value)
	if applyMKVList(canon, name, value) {
		return
	}
	switch name {
	case "DESCRIPTION":
		setMKVText(&canon.Description, value, item.lang)
	case "SYNOPSIS", "SUMMARY":
		setMKVText(&canon.Synopsis, value, item.lang)
	case "COMMENT":
		setMKVText(&canon.Comment, value, item.lang)
	case "DATE_RELEASED":
		setMKVText(&canon.ReleaseDate, value, item.lang)
	case "LAW_RATING":
		setMKVText(&canon.ContentRating, value, item.lang)
	default:
		applyMKVID(canon, name, value, item.lang)
	}
}

//nolint:goconst // SimpleTag names match on-disk Matroska strings
func applyMKVList(canon *Canonical, name, value string) bool {
	if value == "" {
		return false
	}
	switch name {
	case "GENRE":
		canon.Genres = appendUnique(canon.Genres, value)
	case "PRODUCTION_STUDIO", "PUBLISHER":
		canon.Studios = appendUnique(canon.Studios, value)
	default:
		return false
	}

	return true
}

//nolint:goconst // SimpleTag names match on-disk Matroska strings
func applyMKVID(canon *Canonical, name, value, lang string) {
	switch name {
	case "COMPOSER":
		setMKVText(&canon.Composer, value, lang)
	case "IMDB":
		setMKVText(&canon.IDs.IMDB, value, lang)
	case "TMDB":
		setMKVText(&canon.IDs.TMDB, value, lang)
	}
}

func addCrew(canon *Canonical, name, job string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	canon.Crew = append(canon.Crew, Person{Name: name, Job: job})
}

func childTag(item mkvSimple, name string) string {
	for _, child := range item.children {
		if strings.EqualFold(child.name, name) {
			return strings.TrimSpace(child.value)
		}
	}

	return ""
}

func setMKVText(dst **string, value, lang string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	if *dst != nil && !mkvPrimaryLang(lang) {
		return
	}
	*dst = &value
}

func mkvPrimaryLang(lang string) bool {
	switch strings.ToLower(strings.TrimSpace(lang)) {
	case "", "und", "eng", "en":
		return true
	default:
		return false
	}
}

// applyNativeMKV replaces flattened ffprobe tags with level-aware Matroska tags.
// A read failure leaves the ffprobe result unchanged.
func applyNativeMKV(absPath string, fields VideoFields) VideoFields {
	if fields.ProbeScheme != SchemeMatroska {
		return fields
	}

	// #nosec G304 -- absPath is the file ffprobe just read; callers pass a mediafs-resolved path.
	file, err := os.Open(absPath)
	if err != nil {
		return fields
	}
	defer func() { _ = file.Close() }()

	native, err := ReadNativeMKV(file)
	if err != nil {
		return fields
	}

	return overlayNativeMKV(fields, native)
}

func overlayNativeMKV(fields VideoFields, native Canonical) VideoFields {
	fields = overlayMKVPeople(fields, native)
	if native.Show != nil {
		fields.mkvLevel70 = strings.TrimSpace(*native.Show)
	}
	if native.Season != nil {
		fields.Season = native.Season
	}
	if native.Episode != nil {
		fields.Episode = native.Episode
	}
	if native.EpisodeTitle != nil {
		fields.EpisodeTitle = native.EpisodeTitle
	}
	if native.Title != nil && fields.Title == nil {
		fields.Title = native.Title
	}

	return overlayMKVDetails(fields, native)
}

func overlayMKVDetails(fields VideoFields, native Canonical) VideoFields {
	if len(native.Genres) > 0 {
		fields.Genres = append([]string(nil), native.Genres...)
	}
	if fields.Studio == nil {
		fields.Studio = firstString(native.Studios)
	}
	if fields.ContentRating == nil {
		fields.ContentRating = native.ContentRating
	}
	if fields.Description == nil {
		fields.Description = firstStringPtr(native.Description, native.Synopsis)
	}
	if fields.ReleaseDate == nil {
		fields.ReleaseDate = native.ReleaseDate
	}
	if fields.Composer == nil {
		fields.Composer = native.Composer
	}
	if fields.IMDBID == nil {
		fields.IMDBID = native.IDs.IMDB
	}
	if fields.TMDBID == nil {
		fields.TMDBID = native.IDs.TMDB
	}

	return fields
}

func overlayMKVPeople(fields VideoFields, native Canonical) VideoFields {
	if len(native.Cast) > 0 {
		fields.Cast = clonePeople(native.Cast)
		fields.Actors = namesOf(native.Cast)
	}
	if len(native.Crew) > 0 {
		fields.Crew = clonePeople(native.Crew)
		fields.Directors = crewNames(native.Crew, jobDirector)
		fields.Writers = crewNames(native.Crew, jobWriter)
		fields.Producers = crewNames(native.Crew, jobProducer)
	}

	return fields
}

// placeMKVLevel70 stores a collection-level title on the show or the film collection.
func placeMKVLevel70(libraryType access.LibraryType, fields VideoFields) VideoFields {
	title := strings.TrimSpace(fields.mkvLevel70)
	if title == "" {
		return fields
	}
	if libraryType == access.LibraryTypeFilm && fields.Season == nil && fields.Episode == nil {
		if fields.Collection == nil {
			fields.Collection = &title
		}
	} else if fields.Show == nil {
		fields.Show = &title
	}
	fields.mkvLevel70 = ""

	return fields
}
