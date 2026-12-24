package mediafs

import (
	"os"
	"path/filepath"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestService_RootFilePathAndHealth(t *testing.T) {
	t.Parallel()

	allure.Test(
		t,
		"Root, FilePath, and Health expose resolved media paths",
		func(a *allure.Context) {
			t := a.T()
			root := t.TempDir()
			clip := filepath.Join(root, "movies", "clip.mp4")
			err := os.MkdirAll(filepath.Dir(clip), 0o750)
			if err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			err = os.WriteFile(clip, []byte("video"), 0o600)
			if err != nil {
				t.Fatalf("write clip: %v", err)
			}

			svc, err := New(root)
			if err != nil {
				t.Fatalf("new service: %v", err)
			}

			if svc.Root() != root {
				t.Fatalf("root: got %q want %q", svc.Root(), root)
			}
			err = svc.Health()
			if err != nil {
				t.Fatalf("health: %v", err)
			}

			resolved, err := svc.FilePath("movies/clip.mp4")
			if err != nil {
				t.Fatalf("file path: %v", err)
			}
			if resolved != clip {
				t.Fatalf("file path: got %q want %q", resolved, clip)
			}

			err = os.RemoveAll(root)
			if err != nil {
				t.Fatalf("remove root: %v", err)
			}
			healthErr := svc.Health()
			if healthErr == nil {
				t.Fatal("expected health error after root removal")
			}
		},
	)
}

func TestIsVideoExtension_RecognizesKnownContainers(t *testing.T) {
	t.Parallel()

	allure.Test(t, "known video extensions are recognized", func(a *allure.Context) {
		t := a.T()
		for _, ext := range []string{".mp4", ".MKV", ".webm", ".mov"} {
			if !IsVideoExtension(ext) {
				t.Fatalf("expected %q to be video", ext)
			}
		}
		if IsVideoExtension(".txt") {
			t.Fatal("expected txt to be non-video")
		}
	})
}

func TestIsAudioExtension_RecognizesKnownContainers(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		ext  string
		want bool
	}{
		{ext: ".mp3", want: true},
		{ext: ".FLAC", want: true},
		{ext: ".ape", want: true},
		{ext: ".mka", want: true},
		{ext: ".aif", want: true},
		{ext: ".webm", want: false},
		{ext: ".mkv", want: false},
		{ext: ".txt", want: false},
		{ext: ".cue", want: false},
	} {
		allure.Test(t, "audio extension — "+tc.ext, func(a *allure.Context) {
			t := a.T()
			if got := IsAudioExtension(tc.ext); got != tc.want {
				t.Fatalf("IsAudioExtension(%q)=%v want %v", tc.ext, got, tc.want)
			}
		})
	}
}

func TestItemKind_ClassifiesAudioAndKeepsCueOther(t *testing.T) {
	t.Parallel()

	allure.Test(t, "browse kinds for mixed folder listing", func(a *allure.Context) {
		t := a.T()
		cases := []struct {
			ext  string
			want string
		}{
			{ext: ".mkv", want: ItemKindVideo},
			{ext: ".mp3", want: ItemKindAudio},
			{ext: ".flac", want: ItemKindAudio},
			{ext: ".ape", want: ItemKindAudio},
			{ext: ".cue", want: ItemKindOther},
			{ext: ".jpg", want: ItemKindImage},
		}
		for _, tc := range cases {
			if got := ItemKind(false, tc.ext); got != tc.want {
				t.Fatalf("ItemKind(%q)=%q want %q", tc.ext, got, tc.want)
			}
		}
	})
}

func TestDetectMimeTypeByExtension_AudioHoles(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		ext  string
		want string
	}{
		{ext: ".aac", want: "audio/aac"},
		{ext: ".aiff", want: aiffMimeType},
		{ext: ".aif", want: aiffMimeType},
		{ext: ".mp3", want: "audio/mpeg"},
	} {
		allure.Test(t, "audio MIME — "+tc.ext, func(a *allure.Context) {
			t := a.T()
			if got := DetectMimeTypeByExtension(tc.ext, false); got != tc.want {
				t.Fatalf("MIME %q: got %q want %q", tc.ext, got, tc.want)
			}
		})
	}
}
