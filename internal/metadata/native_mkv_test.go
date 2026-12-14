package metadata

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sudoStream/internal/access"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestNativeMKV_LevelsAndRepeatedActors(t *testing.T) {
	t.Parallel()

	allure.Test(t, "matroska tags keep target levels and nested characters", func(a *allure.Context) {
		t := a.T()
		file := mkvTestFile(
			mkvTestTag(mkvTargetCollection, mkvTestSimple("TITLE", "Friends")),
			mkvTestTag(mkvTargetSeason, mkvTestSimple("PART_NUMBER", "1")),
			mkvTestTag(mkvTargetEpisode,
				mkvTestSimple("TITLE", "The One Where Monica Gets a Roommate"),
				mkvTestSimple("PART_NUMBER", "1"),
				mkvTestSimpleNested("ACTOR", "Ana", mkvTestSimple("CHARACTER", "Rachel")),
				mkvTestSimpleNested("ACTOR", "Bo", mkvTestSimple("CHARACTER", "Monica")),
				mkvTestSimpleNested("ACTOR", "Cy", mkvTestSimple("CHARACTER", "Phoebe")),
				mkvTestSimple("DIRECTOR", "A Director"),
			),
		)
		got, err := ReadNativeMKV(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		show := "Friends"
		episodeTitle := "The One Where Monica Gets a Roommate"
		season, episode := 1, 1
		want := Canonical{
			Show:         &show,
			Season:       &season,
			Episode:      &episode,
			EpisodeTitle: &episodeTitle,
			Cast: []Person{
				{Name: "Ana", Character: "Rachel"},
				{Name: "Bo", Character: "Monica"},
				{Name: "Cy", Character: "Phoebe"},
			},
			Crew: []Person{{Name: "A Director", Job: jobDirector}},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("native tags: %+v", got)
		}
	})
}

func TestPlaceMKVLevel70(t *testing.T) {
	t.Parallel()

	allure.Test(t, "collection-level title becomes the show or the film collection", func(a *allure.Context) {
		t := a.T()
		season := 1
		series := placeMKVLevel70(access.LibraryTypeSeries, VideoFields{mkvLevel70: "Friends", Season: &season})
		if series.Show == nil || *series.Show != "Friends" || series.Collection != nil {
			t.Fatalf("series: %+v", series)
		}
		film := placeMKVLevel70(access.LibraryTypeFilm, VideoFields{mkvLevel70: "Batman"})
		if film.Collection == nil || *film.Collection != "Batman" || film.Show != nil {
			t.Fatalf("film: %+v", film)
		}
	})
}

func TestApplyNativeMKV(t *testing.T) {
	t.Parallel()

	allure.Test(t, "native matroska tags replace flattened ffprobe fields", func(a *allure.Context) {
		t := a.T()
		file := mkvTestFile(
			mkvTestTag(mkvTargetCollection,
				mkvTestSimple("TITLE", "Friends"),
				mkvTestSimple("GENRE", "Comedy"),
				mkvTestSimple("PRODUCTION_STUDIO", "Warner"),
			),
			mkvTestTag(mkvTargetEpisode,
				mkvTestSimple("TITLE", "Pilot"),
				mkvTestSimpleLang("TITLE", "Пилот", "rus"),
				mkvTestSimple("DESCRIPTION", "A roommate arrives"),
				mkvTestSimple("IMDB", "tt0108778"),
			),
		)
		path := filepath.Join(t.TempDir(), "episode.mkv")
		err := os.WriteFile(path, file, 0o600)
		if err != nil {
			t.Fatal(err)
		}

		flat := "flat"
		got := applyNativeMKV(path, VideoFields{ProbeScheme: SchemeMatroska, Title: &flat})
		if got.Title == nil || *got.Title != "flat" {
			t.Fatalf("title: %+v", got.Title)
		}
		if got.mkvLevel70 != "Friends" || got.EpisodeTitle == nil || *got.EpisodeTitle != "Pilot" {
			t.Fatalf("levels: %+v", got)
		}
		if len(got.Genres) != 1 || got.Genres[0] != "Comedy" || got.Studio == nil || *got.Studio != "Warner" {
			t.Fatalf("lists: %+v", got)
		}
		if got.Description == nil || *got.Description != "A roommate arrives" || got.IMDBID == nil || *got.IMDBID != "tt0108778" {
			t.Fatalf("text: %+v", got)
		}

		other := applyNativeMKV(path, VideoFields{ProbeScheme: SchemeMP4, Title: &flat})
		if other.EpisodeTitle != nil {
			t.Fatal("non-matroska file was parsed")
		}
		missing := applyNativeMKV(filepath.Join(t.TempDir(), "missing.mkv"), VideoFields{ProbeScheme: SchemeMatroska, Title: &flat})
		if missing.Title == nil || *missing.Title != "flat" || missing.EpisodeTitle != nil {
			t.Fatalf("missing file: %+v", missing)
		}
	})
}

func TestWriteContainerHelpers(t *testing.T) {
	t.Parallel()

	allure.Test(t, "tag and stream writers reject a missing file and skip an empty edit", func(a *allure.Context) {
		t := a.T()
		if err := WriteMKVTags(context.Background(), filepath.Join(t.TempDir(), "empty.mkv"), nil, nil); err != nil {
			t.Fatalf("empty tags: %v", err)
		}
		show := "Friends"
		err := WriteMKVTags(context.Background(), filepath.Join(t.TempDir(), "missing.mkv"), &VideoFields{Show: &show}, nil)
		if !errors.Is(err, ErrFileWriteFailed) {
			t.Fatalf("missing mkv: %v", err)
		}

		if err = WriteStreamEdits(context.Background(), filepath.Join(t.TempDir(), "none.mp4"), nil, nil); err != nil {
			t.Fatalf("empty stream edits: %v", err)
		}
		title := "English"
		err = WriteStreamEdits(context.Background(), filepath.Join(t.TempDir(), "missing.mp4"), nil, []TrackEdit{{
			Index: 1,
			Title: &title,
		}})
		if !errors.Is(err, ErrFileWriteFailed) {
			t.Fatalf("missing stream file: %v", err)
		}
	})
}

func TestStoredProbe(t *testing.T) {
	t.Parallel()

	allure.Test(t, "stored probe is reused only when size and mtime match", func(a *allure.Context) {
		t := a.T()
		stamp := time.Unix(100, 0).UTC()
		size := int64(10)
		title := "Pilot"
		service := &Service{
			access: &memoryAccess{libraries: []access.Library{{
				ID: testLibraryID, RelPath: testLibrarySlug, Type: access.LibraryTypeSeries,
			}}},
			store: &memoryRepository{rows: map[string]Row{
				testLibraryID + "|series/a.mkv": {
					LibraryID: testLibraryID,
					RelPath:   "series/a.mkv",
					Original:  VideoFields{Title: &title},
					FileMtime: &stamp,
					FileSize:  &size,
					ProbedAt:  &stamp,
				},
			}},
		}

		fields, ok := service.StoredProbe(context.Background(), "series/a.mkv", stamp, size)
		if !ok || fields.Title == nil || *fields.Title != "Pilot" {
			t.Fatalf("hit: %+v ok=%v", fields, ok)
		}
		if _, ok = service.StoredProbe(context.Background(), "series/a.mkv", stamp, size+1); ok {
			t.Fatal("accepted a size mismatch")
		}
		var missing *Service
		if _, ok = missing.StoredProbe(context.Background(), "series/a.mkv", stamp, size); ok {
			t.Fatal("nil service returned a probe")
		}
	})
}

func TestCanonicalFromVideo_KeepsCastCharacters(t *testing.T) {
	t.Parallel()

	allure.Test(t, "stored cast keeps the character read from a native tag", func(a *allure.Context) {
		t := a.T()
		fields := overlayNativeMP4(VideoFields{}, Canonical{
			Cast: []Person{{Name: "Ana", Character: "Pilot"}},
			Crew: []Person{{Name: "A Director", Job: jobDirector}},
		})
		got := CanonicalFromVideo(fields)
		if len(got.Cast) != 1 || got.Cast[0].Name != "Ana" || got.Cast[0].Character != "Pilot" {
			t.Fatalf("cast: %+v", got.Cast)
		}
		if len(fields.Directors) != 1 || fields.Directors[0] != "A Director" {
			t.Fatalf("directors: %+v", fields.Directors)
		}
	})
}

func mkvTestFile(tags ...[]byte) []byte {
	body := ebmlMaster(0x1254C367, tags...)
	segment := ebmlMaster(0x18538067, body)
	header := ebmlMaster(0x1A45DFA3,
		ebmlUint(0x4286, 1),
		ebmlUint(0x42F7, 1),
		ebmlUint(0x42F2, 4),
		ebmlUint(0x42F3, 8),
		ebmlString(0x4282, "matroska"),
		ebmlUint(0x4287, 4),
		ebmlUint(0x4285, 2),
	)

	return append(header, segment...)
}

func mkvTestTag(target int, simples ...[]byte) []byte {
	children := [][]byte{ebmlMaster(0x63C0, ebmlUint(0x68CA, uint64(target)))}
	children = append(children, simples...)

	return ebmlMaster(0x7373, children...)
}

func mkvTestSimple(name, value string) []byte {
	return ebmlMaster(0x67C8, ebmlString(0x45A3, name), ebmlString(0x4487, value))
}

func mkvTestSimpleLang(name, value, lang string) []byte {
	return ebmlMaster(0x67C8, ebmlString(0x45A3, name), ebmlString(0x4487, value), ebmlString(0x447A, lang))
}

func mkvTestSimpleNested(name, value string, nested ...[]byte) []byte {
	children := [][]byte{ebmlString(0x45A3, name), ebmlString(0x4487, value)}
	children = append(children, nested...)

	return ebmlMaster(0x67C8, children...)
}

func ebmlMaster(id uint64, children ...[]byte) []byte {
	return ebmlElement(id, bytes.Join(children, nil))
}

func ebmlUint(id, value uint64) []byte {
	return ebmlElement(id, []byte{byte(value)})
}

func ebmlString(id uint64, value string) []byte {
	return ebmlElement(id, []byte(value))
}

func ebmlElement(id uint64, data []byte) []byte {
	return append(append(ebmlID(id), ebmlSize(len(data))...), data...)
}

func ebmlID(id uint64) []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, id)
	for len(buf) > 1 && buf[0] == 0 {
		buf = buf[1:]
	}

	return buf
}

func ebmlSize(size int) []byte {
	if size < 0x7F {
		return []byte{0x80 | byte(size)}
	}

	return []byte{byte(0x40 | (size >> 8)), byte(size)}
}
