package metadata

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strings"

	mp4 "github.com/abema/go-mp4"
)

const (
	mp4FullBoxHeader = 8
	mp4BoxHeader     = 4
	mp4FreeformLimit = 1 << 20
	extcFieldCount   = 4
	extcMinFields    = 3
)

// skipMP4Box tells the box walker to ignore this box.
//
//nolint:nilnil // go-mp4 uses a nil result to mean "do not keep this box"
func skipMP4Box() (any, error) {
	return nil, nil
}

// ReadNativeMP4 reads movie-level Apple freeform metadata from a seekable MP4.
// A file without matching atoms yields empty fields and no error.
func ReadNativeMP4(r io.ReadSeeker) (Canonical, error) {
	var fields Canonical
	path := []string{"moov", "udta", "meta", "ilst", "----"}
	_, err := mp4.ReadBoxStructure(r, func(handle *mp4.ReadHandle) (any, error) {
		return walkAppleFreeform(handle, path, &fields)
	})
	if err != nil {
		return Canonical{}, fmt.Errorf("read mp4 freeform: %w", err)
	}

	return fields, nil
}

// applyNativeMP4 fills cast, crew, studio, and rating that ffprobe cannot see.
// A read failure leaves the ffprobe result unchanged.
func applyNativeMP4(absPath string, fields VideoFields) VideoFields {
	if fields.ProbeScheme != SchemeMP4 && fields.ProbeScheme != SchemeQuickTime {
		return fields
	}

	// #nosec G304 -- absPath is the file ffprobe just read; callers pass a mediafs-resolved path.
	file, err := os.Open(absPath)
	if err != nil {
		return fields
	}
	defer func() { _ = file.Close() }()

	native, err := ReadNativeMP4(file)
	if err != nil {
		return fields
	}

	return overlayNativeMP4(fields, native)
}

func overlayNativeMP4(fields VideoFields, native Canonical) VideoFields {
	if len(native.Cast) > 0 && len(fields.Cast) == 0 {
		fields.Cast = clonePeople(native.Cast)
		if len(fields.Actors) == 0 {
			fields.Actors = namesOf(native.Cast)
		}
	}
	if len(native.Crew) > 0 && len(fields.Crew) == 0 {
		fields = fillNativeCrew(fields, native.Crew)
	}
	if fields.Studio == nil {
		fields.Studio = firstString(native.Studios)
	}
	if fields.ContentRating == nil {
		fields.ContentRating = native.ContentRating
	}

	return fields
}

func fillNativeCrew(fields VideoFields, crew []Person) VideoFields {
	fields.Crew = clonePeople(crew)
	if len(fields.Directors) == 0 {
		fields.Directors = crewNames(crew, jobDirector)
	}
	if len(fields.Writers) == 0 {
		fields.Writers = crewNames(crew, jobWriter)
	}
	if len(fields.Producers) == 0 {
		fields.Producers = crewNames(crew, jobProducer)
	}

	return fields
}

func walkAppleFreeform(handle *mp4.ReadHandle, path []string, fields *Canonical) (any, error) {
	depth := len(handle.Path) - 1
	if depth >= len(path) {
		return readFreeformPart(handle)
	}
	if handle.BoxInfo.Type != mp4.StrToBoxType(path[depth]) {
		return skipMP4Box()
	}
	if depth < len(path)-1 {
		_, err := handle.Expand()
		if err != nil {
			return nil, fmt.Errorf("expand mp4 box: %w", err)
		}

		return skipMP4Box()
	}

	parts := map[string]string{}
	_, err := handle.Expand(parts)
	if err != nil {
		return nil, fmt.Errorf("expand mp4 freeform: %w", err)
	}
	if parts["mean"] == "com.apple.iTunes" {
		applyMP4Freeform(fields, parts["name"], parts["data"])
	}

	return skipMP4Box()
}

func readFreeformPart(handle *mp4.ReadHandle) (any, error) {
	key := handle.BoxInfo.Type.String()
	prefix := mp4BoxHeader
	switch key {
	case "data":
		prefix = mp4FullBoxHeader
	case "mean", "name":
	default:
		return skipMP4Box()
	}

	size := handle.BoxInfo.Size - handle.BoxInfo.HeaderSize
	if size < uint64(prefix) || size > mp4FreeformLimit {
		return skipMP4Box()
	}

	var buf bytes.Buffer
	_, err := handle.ReadData(&buf)
	if err != nil {
		return nil, fmt.Errorf("read mp4 freeform part: %w", err)
	}
	if len(handle.Params) == 0 {
		return skipMP4Box()
	}
	parts, ok := handle.Params[0].(map[string]string)
	if !ok {
		return skipMP4Box()
	}
	parts[key] = string(buf.Bytes()[prefix:])

	return skipMP4Box()
}

type mp4PlistText struct {
	XMLName xml.Name `xml:""`
	Text    string   `xml:",chardata"`
}

type mp4PlistDict struct {
	XMLName xml.Name       `xml:"dict"`
	Items   []mp4PlistText `xml:",any"`
}

type mp4PlistItem struct {
	XMLName xml.Name       `xml:""`
	Text    string         `xml:",chardata"`
	Dicts   []mp4PlistDict `xml:"dict"`
}

type itunesPlist struct {
	XMLName xml.Name `xml:"plist"`
	Dict    struct {
		XMLName xml.Name       `xml:"dict"`
		Items   []mp4PlistItem `xml:",any"`
	} `xml:"dict"`
}

func applyMP4Freeform(fields *Canonical, name, data string) {
	switch name {
	case "iTunEXTC":
		parts := strings.SplitN(data, "|", extcFieldCount)
		if len(parts) >= extcMinFields {
			if rating := strings.TrimSpace(parts[1]); rating != "" {
				fields.ContentRating = &rating
			}
		}
	case "iTunMOVI":
		var plist itunesPlist
		if xml.Unmarshal([]byte(data), &plist) != nil {
			return
		}
		items := plist.Dict.Items
		for i := 1; i < len(items); i += 2 {
			if items[i-1].XMLName.Local == "key" {
				applyMP4MovieItem(fields, items[i-1].Text, items[i])
			}
		}
	}
}

func applyMP4MovieItem(fields *Canonical, key string, item mp4PlistItem) {
	if key == "studio" && item.XMLName.Local == "string" {
		if studio := strings.TrimSpace(item.Text); studio != "" {
			fields.Studios = append(fields.Studios, studio)
		}

		return
	}
	if item.XMLName.Local != "array" {
		return
	}
	for _, dict := range item.Dicts {
		person := personFromPlist(dict)
		if person.Name == "" {
			continue
		}
		placeMoviePerson(fields, key, person)
	}
}

func placeMoviePerson(fields *Canonical, key string, person Person) {
	switch key {
	case personRoleCast:
		fields.Cast = append(fields.Cast, person)
	case "directors":
		person.Job = jobDirector
		fields.Crew = append(fields.Crew, person)
	case "screenwriters":
		person.Job = jobWriter
		fields.Crew = append(fields.Crew, person)
	case "producers":
		person.Job = jobProducer
		fields.Crew = append(fields.Crew, person)
	}
}

func personFromPlist(dict mp4PlistDict) Person {
	var person Person
	for index := 1; index < len(dict.Items); index += 2 {
		key, value := dict.Items[index-1], dict.Items[index]
		if key.XMLName.Local != "key" || value.XMLName.Local != "string" {
			continue
		}
		switch key.Text {
		case "name":
			person.Name = strings.TrimSpace(value.Text)
		case "character", "role":
			person.Character = strings.TrimSpace(value.Text)
		}
	}

	return person
}
