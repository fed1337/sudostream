package metadata

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestMKVTagsXML_LevelsAndCharacters(t *testing.T) {
	t.Parallel()

	allure.Test(t, "mkvpropedit document keeps levels, characters, and unmanaged tags", func(a *allure.Context) {
		t := a.T()
		show := "Friends"
		title := "The One"
		sortTitle := "One, The"
		original := "L'Un"
		imdb := "tt1"
		season, episode, year := 1, 5, 1994
		xml := mkvTagsXML(VideoFields{
			Show:          &show,
			Season:        &season,
			Episode:       &episode,
			EpisodeTitle:  &title,
			SortTitle:     &sortTitle,
			OriginalTitle: &original,
			Year:          &year,
			IMDBID:        &imdb,
			Genres:        []string{"Comedy", "Drama"},
			Cast:          []Person{{Name: "Ana", Character: "Rachel"}, {Name: "Bo"}},
		}, []mkvTag{
			{target: mkvTargetEpisode, items: []mkvSimple{
				{name: "TITLE", value: "Old"},
				{name: "TITLE", value: "Пилот", lang: "rus"},
				{name: "ACTOR", value: "Gone"},
				{name: "ENCODER", value: "Lavf"},
			}},
			{target: 30, items: []mkvSimple{{name: "TITLE", value: "Part"}}},
		})
		for _, piece := range []string{
			"<TargetTypeValue>70</TargetTypeValue></Targets><Simple><Name>TITLE</Name><String>Friends</String></Simple>",
			"<TargetTypeValue>60</TargetTypeValue></Targets><Simple><Name>PART_NUMBER</Name><String>1</String></Simple>",
			"<Name>TITLE</Name><String>The One</String><Simple><Name>SORT_WITH</Name><String>One, The</String></Simple></Simple>",
			"<Name>ORIGINAL</Name><String></String><Simple><Name>TITLE</Name><String>L&#39;Un</String>",
			"<Name>ACTOR</Name><String>Ana</String><Simple><Name>CHARACTER</Name><String>Rachel</String></Simple></Simple>",
			"<Name>ACTOR</Name><String>Bo</String></Simple>",
			"<Name>GENRE</Name><String>Comedy</String></Simple><Simple><Name>GENRE</Name><String>Drama</String>",
			"<Name>DATE_RELEASED</Name><String>1994</String>",
			"<Name>IMDB</Name><String>tt1</String>",
			"<Name>TITLE</Name><String>Пилот</String><TagLanguage>rus</TagLanguage>",
			"<Name>ENCODER</Name><String>Lavf</String>",
			"<TargetTypeValue>30</TargetTypeValue></Targets><Simple><Name>TITLE</Name><String>Part</String>",
		} {
			if !strings.Contains(xml, piece) {
				t.Fatalf("missing %s in %s", piece, xml)
			}
		}
		for _, dropped := range []string{"<String>Old</String>", "<String>Gone</String>"} {
			if strings.Contains(xml, dropped) {
				t.Fatalf("managed tag %s should be replaced: %s", dropped, xml)
			}
		}
		if mkvTagsXML(VideoFields{}, nil) != "" {
			t.Fatal("empty fields should produce no document")
		}
	})
}

func TestMKVTrackArgs(t *testing.T) {
	t.Parallel()

	allure.Test(t, "track edits map to mkvpropedit header edits by 1-based track", func(a *allure.Context) {
		t := a.T()
		title := "English"
		empty := ""
		language := "eng"
		on := true
		off := false
		got := mkvTrackArgs([]TrackEdit{
			{Index: 1, Title: &title, Language: &language, Default: &on, Forced: &off},
			{Index: 2, Title: &empty, Language: &empty},
			{Index: 3},
		})
		want := "--edit track:2 --set name=English --set language=eng --set flag-default=1 --set flag-forced=0 " +
			"--edit track:3 --delete name --set language=und"
		if strings.Join(got, " ") != want {
			t.Fatalf("args %q", strings.Join(got, " "))
		}
	})
}

func TestStreamEditArgs(t *testing.T) {
	t.Parallel()

	allure.Test(t, "stream edits map to ffmpeg metadata and disposition flags", func(a *allure.Context) {
		t := a.T()
		title := "English"
		language := "eng"
		on := true
		off := false
		got := streamEditArgs([]TrackEdit{{
			Index:    2,
			Title:    &title,
			Language: &language,
			Default:  &on,
			Forced:   &off,
		}})
		want := "-metadata:s:2 title=English -metadata:s:2 handler_name=English " +
			"-metadata:s:2 language=eng -disposition:s:2 default"
		if strings.Join(got, " ") != want {
			t.Fatalf("args %q", strings.Join(got, " "))
		}
	})
}

const fakeMKVPropedit = `#!/bin/sh
out="$(dirname "$0")"
printf '%s\n' "$@" > "$out/args"
for arg in "$@"; do
  case "$arg" in global:?*) cp "${arg#global:}" "$out/tags.xml" ;; esac
done
`

// Not parallel: t.Setenv swaps PATH for a fake mkvpropedit.
func TestWriteMatroska(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fake  bool
		tags  bool
		track bool
		check func(t *testing.T, dir string, err error)
	}{
		{name: "tags and tracks in one mkvpropedit call", fake: true, tags: true, track: true, check: func(t *testing.T, dir string, err error) {
			if err != nil {
				t.Fatal(err)
			}
			args, _ := os.ReadFile(filepath.Join(dir, "args"))
			if !strings.Contains(string(args), "--tags\nglobal:") || !strings.Contains(string(args), "--edit\ntrack:3\n--set\nname=Commentary") {
				t.Fatalf("args: %s", args)
			}
			xml, _ := os.ReadFile(filepath.Join(dir, "tags.xml"))
			for _, piece := range []string{"<String>New</String>", "<String>Lavf</String>"} {
				if !strings.Contains(string(xml), piece) {
					t.Fatalf("missing %s in %s", piece, xml)
				}
			}
		}},
		{name: "track-only edit leaves tags alone", fake: true, track: true, check: func(t *testing.T, dir string, err error) {
			if err != nil {
				t.Fatal(err)
			}
			args, _ := os.ReadFile(filepath.Join(dir, "args"))
			if strings.Contains(string(args), "--tags") {
				t.Fatalf("args: %s", args)
			}
		}},
		{name: "missing mkvpropedit keeps tags in the library", tags: true, check: func(t *testing.T, _ string, err error) {
			if err != nil {
				t.Fatalf("tags without mkvpropedit should not fail: %v", err)
			}
		}},
		{name: "missing mkvpropedit refuses track edits", track: true, check: func(t *testing.T, _ string, err error) {
			if !errors.Is(err, ErrFileWriteFailed) {
				t.Fatalf("expected write failure, got %v", err)
			}
		}},
	} {
		allure.Test(t, "matroska write — "+tc.name, func(a *allure.Context) {
			t := a.T()
			bin := t.TempDir()
			if tc.fake {
				err := os.WriteFile(filepath.Join(bin, "mkvpropedit"), []byte(fakeMKVPropedit), 0o700) //nolint:gosec // test script
				if err != nil {
					t.Fatal(err)
				}
				t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			} else {
				t.Setenv("PATH", bin)
			}
			path := filepath.Join(t.TempDir(), "a.mkv")
			err := os.WriteFile(path, mkvTestFile(mkvTestTag(mkvTargetEpisode,
				mkvTestSimple("TITLE", "Old"),
				mkvTestSimple("ENCODER", "Lavf"),
			)), 0o600)
			if err != nil {
				t.Fatal(err)
			}
			var tags map[string]string
			title := "New"
			if tc.tags {
				tags = map[string]string{"title": title}
			}
			var tracks []TrackEdit
			if tc.track {
				name := "Commentary"
				tracks = []TrackEdit{{Index: 2, Title: &name}}
			}
			service := &Service{}
			err = service.writeContainer(context.Background(), path, SchemeMatroska, tags, VideoFields{Title: &title}, tracks)
			tc.check(t, bin, err)
		})
	}
}

func TestMatroskaFile(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		scheme, path string
		want         bool
	}{
		{SchemeMatroska, "a.mp4", true},
		{SchemeMP4, "a.mkv", false},
		{"", "a.MKV", true},
		{"", "a.webm", true},
		{"", "a.mov", false},
	} {
		allure.Test(t, "matroska detection — "+tc.scheme+" "+tc.path, func(a *allure.Context) {
			if matroskaFile(tc.scheme, tc.path) != tc.want {
				a.T().Fatalf("matroskaFile(%q, %q) != %v", tc.scheme, tc.path, tc.want)
			}
		})
	}
}
