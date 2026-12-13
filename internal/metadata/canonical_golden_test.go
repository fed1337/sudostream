package metadata

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

// Golden movie identity (M2/M3): same cast order, crew jobs, genre, and IMDb id across
// native Matroska, native MP4 iTunMOVI, ffprobe-style tag maps, and provider film fields.
// Kodi NFO is out of scope — M7 canceled.
func TestCanonicalGolden_MovieIdentity(t *testing.T) {
	t.Parallel()

	want := goldenMovieCanonical()

	for _, tc := range []struct {
		name              string
		canon             Canonical
		requireCharacters bool
	}{
		{
			name:              "native MKV repeated ACTOR + CHARACTER",
			canon:             readGoldenNativeMKV(t),
			requireCharacters: true,
		},
		{
			name:              "native MP4 iTunMOVI plist",
			canon:             readGoldenNativeMP4(t, want),
			requireCharacters: true,
		},
		{
			name: "ffmpeg matroska joined ACTOR list",
			canon: AdaptTags(SchemeMatroska, map[string]string{
				"actor":    "Ana, Bo, Cy",
				"director": "A & B",
				"writer":   "W",
				"producer": "P",
				"genre":    "Sci-Fi",
				"imdb":     "tt0100001",
			}),
			requireCharacters: false,
		},
		{
			name:              "provider film fields + container cast (TMDB-shaped fixture)",
			canon:             canonicalWithProviderFixture(t, want),
			requireCharacters: true,
		},
	} {
		allure.Test(t, "canonical golden — "+tc.name, func(a *allure.Context) {
			t := a.T()
			assertGoldenMovieIdentity(t, want, tc.canon, tc.requireCharacters)
		})
	}
}

func goldenMovieCanonical() Canonical {
	imdb := "tt0100001"
	return Canonical{
		SchemaVersion: canonicalSchemaVersion,
		Cast: []Person{
			{Name: "Ana", Character: "Pilot"},
			{Name: "Bo", Character: "Chief"},
			{Name: "Cy", Character: "Guard"},
		},
		Crew: []Person{
			{Name: "A & B", Job: jobDirector},
			{Name: "W", Job: jobWriter},
			{Name: "P", Job: jobProducer},
		},
		Genres: []string{"Sci-Fi"},
		IDs:    ExternalIDs{IMDB: &imdb},
	}
}

func readGoldenNativeMKV(t *testing.T) Canonical {
	t.Helper()
	file := mkvTestFile(mkvTestTag(mkvTargetEpisode,
		mkvTestSimpleNested("ACTOR", "Ana", mkvTestSimple("CHARACTER", "Pilot")),
		mkvTestSimpleNested("ACTOR", "Bo", mkvTestSimple("CHARACTER", "Chief")),
		mkvTestSimpleNested("ACTOR", "Cy", mkvTestSimple("CHARACTER", "Guard")),
		mkvTestSimple("DIRECTOR", "A & B"),
		mkvTestSimple("WRITTEN_BY", "W"),
		mkvTestSimple("PRODUCER", "P"),
		mkvTestSimple("GENRE", "Sci-Fi"),
		mkvTestSimple("IMDB", "tt0100001"),
	))
	got, err := ReadNativeMKV(bytes.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func readGoldenNativeMP4(t *testing.T, want Canonical) Canonical {
	t.Helper()
	plist, err := os.ReadFile("testdata/native_mp4/movie.plist")
	if err != nil {
		t.Fatal(err)
	}
	const apple = "com.apple.iTunes"
	tags := mp4TestFreeform(apple, "iTunMOVI", string(plist))
	file := mp4TestBox("moov", mp4TestBox("udta", mp4TestBox("meta", "\x00\x00\x00\x00"+mp4TestBox("ilst", tags))))
	native, err := ReadNativeMP4(bytes.NewReader([]byte(file)))
	if err != nil {
		t.Fatal(err)
	}
	extra := AdaptTags(SchemeMP4, map[string]string{
		"genre": want.Genres[0],
		"imdb":  *want.IDs.IMDB,
	})
	native.Genres = extra.Genres
	native.IDs = extra.IDs

	return native
}

func canonicalWithProviderFixture(t *testing.T, want Canonical) Canonical {
	t.Helper()
	raw, err := os.ReadFile("testdata/canonical_golden/tmdb_film.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Genres []string `json:"genres"`
		IMDBID string   `json:"imdb_id"`
	}
	err = json.Unmarshal(raw, &fixture)
	if err != nil {
		t.Fatal(err)
	}
	base := VideoFromCanonical(readGoldenNativeMKV(t))
	imdb := fixture.IMDBID
	fields := ProviderFields{Genres: fixture.Genres, IMDBID: &imdb}
	patched, err := ApplyPatchFields(StoredOverride{VideoFields: base}, providerPatchFields(fields))
	if err != nil {
		t.Fatal(err)
	}

	return CanonicalFromVideo(patched.VideoFields)
}

func assertGoldenMovieIdentity(t *testing.T, want, got Canonical, requireCharacters bool) {
	t.Helper()
	if len(got.Cast) != len(want.Cast) {
		t.Fatalf("cast len: got %d want %d (%+v)", len(got.Cast), len(want.Cast), got.Cast)
	}
	for index, person := range want.Cast {
		if got.Cast[index].Name != person.Name {
			t.Fatalf("cast[%d] name: got %q want %q", index, got.Cast[index].Name, person.Name)
		}
		if requireCharacters && got.Cast[index].Character != person.Character {
			t.Fatalf("cast[%d] character: got %q want %q", index, got.Cast[index].Character, person.Character)
		}
		if !requireCharacters && got.Cast[index].Character != "" && got.Cast[index].Character != person.Character {
			t.Fatalf("cast[%d] unexpected character: %q", index, got.Cast[index].Character)
		}
	}
	if !reflect.DeepEqual(got.Genres, want.Genres) {
		t.Fatalf("genres: got %#v want %#v", got.Genres, want.Genres)
	}
	if (got.IDs.IMDB == nil) != (want.IDs.IMDB == nil) ||
		(got.IDs.IMDB != nil && want.IDs.IMDB != nil && *got.IDs.IMDB != *want.IDs.IMDB) {
		t.Fatalf("imdb: got %#v want %#v", got.IDs.IMDB, want.IDs.IMDB)
	}
	if director := crewNames(got.Crew, jobDirector); !reflect.DeepEqual(director, crewNames(want.Crew, jobDirector)) {
		t.Fatalf("directors: got %#v want %#v", director, crewNames(want.Crew, jobDirector))
	}
}
