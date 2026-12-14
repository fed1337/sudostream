package metadata

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sudoStream/internal/mediafs"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

// Real containers through Service.Patch with the shipped writers: ffmpeg remux
// for MP4/MOV, mkvpropedit for MKV. Runs where the tools are installed (the
// app image has all three).

func requireTools(t *testing.T, tools ...string) {
	t.Helper()
	for _, tool := range tools {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not installed", tool)
		}
	}
}

func realFixture(t *testing.T, root, name string, extra ...string) (string, string) {
	t.Helper()
	dir := filepath.Join(root, testLibrarySlug, "Friends")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, name)
	args := []string{
		"-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=d=1:s=64x48:r=5",
		"-f", "lavfi", "-i", "sine=d=1",
		"-f", "lavfi", "-i", "sine=d=1:f=880",
		"-map", "0", "-map", "1", "-map", "2",
		"-c:v", "mpeg4", "-c:a", "aac",
	}
	args = append(append(args, extra...), abs)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg fixture: %v %s", err, out)
	}

	return abs, testLibrarySlug + "/Friends/" + name
}

func realService(t *testing.T, root string) *Service {
	t.Helper()
	media, err := mediafs.New(root)
	if err != nil {
		t.Fatal(err)
	}

	return &Service{media: media, access: seriesCatalog(), store: &memoryRepository{rows: map[string]Row{}}}
}

func indexReal(t *testing.T, service *Service, abs, rel string) {
	t.Helper()
	probed, err := ProbePath(abs)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		t.Fatal(err)
	}
	probed = placeMKVLevel70(seriesCatalog().libraries[0].Type, probed)
	err = service.store.UpsertOriginal(context.Background(), testLibraryID, rel, probed, info.ModTime(), info.Size(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
}

func episodePatch(extra map[string]*jsonValue) map[string]*jsonValue {
	fields := map[string]*jsonValue{
		fieldTitle:        {raw: "The One With the Sonogram"},
		fieldShow:         {raw: "Friends"},
		fieldSeason:       {raw: float64(1)},
		fieldEpisode:      {raw: float64(2)},
		fieldGenres:       {raw: []any{"Comedy", "Romance"}},
		fieldDescription:  {raw: "Ross finds out"},
		fieldActors:       {raw: []any{"Jennifer Aniston", "Courteney Cox", "Lisa Kudrow"}},
		fieldReleaseDate:  {raw: "1994-09-29"},
		fieldEpisodeTitle: {raw: "The One With the Sonogram"},
	}
	for key, value := range extra {
		fields[key] = value
	}

	return fields
}

func commentaryTrack() []TrackEdit {
	title := "Commentary"
	language := "eng"
	off := false

	return []TrackEdit{{Index: 2, Title: &title, Language: &language, Default: &off}}
}

func assertEpisode(t *testing.T, got VideoFields) {
	t.Helper()
	if got.Show == nil || *got.Show != "Friends" || got.Season == nil || *got.Season != 1 ||
		got.Episode == nil || *got.Episode != 2 {
		t.Fatalf("show/season/episode: %v %v %v", got.Show, got.Season, got.Episode)
	}
	if !slices.Equal(got.Genres, []string{"Comedy", "Romance"}) {
		t.Fatalf("genres: %v", got.Genres)
	}
	if got.Description == nil || *got.Description != "Ross finds out" {
		t.Fatalf("description: %v", got.Description)
	}
}

func audioTitle(got VideoFields, index int) string {
	for _, stream := range got.Streams {
		if stream.Index == index {
			return stream.Title
		}
	}

	return ""
}

func TestFileWrite_RealContainers(t *testing.T) {
	t.Parallel()

	allure.Test(t, "real file write — mkv keeps levels, repeated actors, characters, and unmanaged tags", func(a *allure.Context) {
		t := a.T()
		requireTools(t, "ffmpeg", "ffprobe", "mkvpropedit")
		root := t.TempDir()
		abs, rel := realFixture(t, root, "S01E02.mkv", "-metadata", "COMMENT=keep me")
		service := realService(t, root)
		indexReal(t, service, abs, rel)

		response, err := service.Patch(context.Background(), rel, PatchRequest{
			Target: PatchTargetFile,
			Fields: episodePatch(map[string]*jsonValue{fieldDirectors: {raw: []any{"James Burrows"}}}),
			Tracks: commentaryTrack(),
		}, "user-1")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("mkv library_only: %v", response.LibraryOnly)
		if slices.Contains(response.LibraryOnly, fieldActors) || slices.Contains(response.LibraryOnly, fieldShow) {
			t.Fatalf("mkv should store actors and show: %v", response.LibraryOnly)
		}

		file, err := os.Open(abs) // #nosec G304 -- test temp file
		if err != nil {
			t.Fatal(err)
		}
		tags, err := readMKVGlobalTags(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		native := canonicalFromMKVTags(tags)
		if native.Show == nil || *native.Show != "Friends" || native.EpisodeTitle == nil ||
			*native.EpisodeTitle != "The One With the Sonogram" || native.Season == nil || *native.Season != 1 {
			t.Fatalf("levels: %+v", native)
		}
		if names := namesOf(native.Cast); !slices.Equal(names, []string{"Jennifer Aniston", "Courteney Cox", "Lisa Kudrow"}) {
			t.Fatalf("repeated actors: %v", names)
		}
		probed, err := ProbePath(abs)
		if err != nil {
			t.Fatal(err)
		}
		assertEpisode(t, placeMKVLevel70(seriesCatalog().libraries[0].Type, probed))
		if !strings.Contains(strings.Join(mapsValues(probed.ProbeRaw), "|"), "keep me") {
			t.Fatalf("unmanaged COMMENT lost: %v", probed.ProbeRaw)
		}
		if audioTitle(probed, 2) != "Commentary" {
			t.Fatalf("track title: %+v", probed.Streams)
		}

		cast := []Person{{Name: "Jennifer Aniston", Character: "Rachel"}, {Name: "Courteney Cox", Character: "Monica"}}
		err = WriteMKVTags(context.Background(), abs, &VideoFields{Cast: cast, Show: native.Show, Season: native.Season}, nil)
		if err != nil {
			t.Fatal(err)
		}
		file, err = os.Open(abs) // #nosec G304 -- test temp file
		if err != nil {
			t.Fatal(err)
		}
		again, err := ReadNativeMKV(file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(again.Cast) != 2 || again.Cast[1].Character != "Monica" {
			t.Fatalf("nested characters: %+v", again.Cast)
		}
	})

	for _, name := range []string{"S01E03.mp4", "S01E04.mov"} {
		allure.Test(t, "real file write — "+filepath.Ext(name)+" keeps iTunes freeform atoms across the remux", func(a *allure.Context) {
			t := a.T()
			requireTools(t, "ffmpeg", "ffprobe")
			root := t.TempDir()
			abs, rel := realFixture(t, root, name)
			movie := `<plist><dict><key>cast</key><array><dict><key>name</key><string>Ana</string>` +
				`<key>character</key><string>Pilot</string></dict></array></dict></plist>`
			if err := insertMP4Freeform(abs, []byte(mp4TestFreeform("com.apple.iTunes", "iTunMOVI", movie))); err != nil {
				t.Fatal(err)
			}
			service := realService(t, root)
			indexReal(t, service, abs, rel)

			response, err := service.Patch(context.Background(), rel, PatchRequest{
				Target: PatchTargetFile,
				Fields: episodePatch(nil),
				Tracks: commentaryTrack(),
			}, "user-1")
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s library_only: %v", name, response.LibraryOnly)
			if !slices.Contains(response.LibraryOnly, fieldActors) {
				t.Fatalf("actors cannot be written to %s and must stay in the library: %v", name, response.LibraryOnly)
			}
			if response.Effective.Title == nil || *response.Effective.Title != "The One With the Sonogram" {
				t.Fatalf("title: %v", response.Effective.Title)
			}

			probed, err := ProbePath(abs)
			if err != nil {
				t.Fatal(err)
			}
			if probed.Title == nil || *probed.Title != "The One With the Sonogram" {
				t.Fatalf("file title: %v", probed.Title)
			}
			if len(probed.Cast) != 1 || probed.Cast[0].Character != "Pilot" {
				t.Fatalf("iTunMOVI cast lost in remux: %+v", probed.Cast)
			}
			if filepath.Ext(name) == ".mp4" {
				assertEpisode(t, probed)
				if slices.Contains(response.LibraryOnly, fieldShow) {
					t.Fatalf("mp4 stores show: %v", response.LibraryOnly)
				}
			}
			if audioTitle(probed, 2) != "Commentary" {
				t.Fatalf("track title: %+v", probed.Streams)
			}
			if !slices.Equal(probed.Genres, []string{"Comedy", "Romance"}) {
				t.Fatalf("genres: %v", probed.Genres)
			}
		})
	}
}

func mapsValues(values map[string]string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, value)
	}

	return out
}
