package mediafs

import (
	"os"
	"path/filepath"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestSplitBaseAndExt(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		in   string
		base string
		ext  string
	}{
		{name: "simple", in: "Movie.MKV", base: "Movie", ext: "mkv"},
		{name: "compound", in: "backup.tar.gz", base: "backup", ext: "tar.gz"},
		{name: "trailing dot", in: "file.", base: "file.", ext: ""},
		{name: "leading dot is not an extension split here", in: ".gitignore", base: ".gitignore", ext: ""},
		{name: "folder-like title", in: "Show.S01", base: "Show", ext: "s01"},
	} {
		allure.Test(t, "file name split — "+tc.name, func(a *allure.Context) {
			t := a.T()
			base, ext := SplitBaseAndExt(tc.in)
			if base != tc.base || ext != tc.ext {
				t.Fatalf("base=%q ext=%q", base, ext)
			}
		})
	}
}

func TestApplyBrowseQuery_NaturalOrderAndStats(t *testing.T) {
	t.Parallel()

	allure.Test(t, "browse query sorts naturally and counts the filtered folder", func(a *allure.Context) {
		t := a.T()
		response := BrowseResponse{Folder: Item{Children: []Item{
			{Name: "file10.mkv", Path: "file10.mkv", Extension: "mkv", Kind: ItemKindVideo, Size: 10},
			{Name: "file2.mkv", Path: "file2.mkv", Extension: "mkv", Kind: ItemKindVideo, Size: 2},
			{Name: "Show.S01", Path: "Show.S01", IsDir: true, Kind: ItemKindFolder, BaseName: "Show.S01"},
			{Name: "notes.txt", Path: "notes.txt", Extension: "txt", Kind: ItemKindDocument, Size: 4},
		}}}
		ApplyBrowseQuery(&response, BrowseQuery{Limit: 10})
		if response.Total != 4 || response.Folder.Children[0].Name != "Show.S01" {
			t.Fatalf("children=%v", namesOf(response.Folder.Children))
		}
		if response.Folder.Children[1].Name != "file2.mkv" || response.Folder.Children[2].Name != "file10.mkv" {
			t.Fatalf("natural=%v", namesOf(response.Folder.Children))
		}
		if response.FolderStats.Folders != 1 || response.FolderStats.Files != 3 || response.FolderStats.Bytes != 16 {
			t.Fatalf("stats=%+v", response.FolderStats)
		}

		ApplyBrowseQuery(&response, BrowseQuery{Q: "FILE", Kinds: []string{ItemKindVideo}, Limit: 10})
		if response.Total != 2 {
			t.Fatalf("filtered=%v", namesOf(response.Folder.Children))
		}

		sized := BrowseResponse{Folder: Item{Children: []Item{
			{Name: "small.mkv", Path: "small.mkv", Kind: ItemKindVideo, Size: 1, ModifiedAt: "2020-01-01T00:00:00Z"},
			{Name: "big.mkv", Path: "big.mkv", Kind: ItemKindVideo, Size: 50, ModifiedAt: "2024-01-01T00:00:00Z"},
		}}}
		ApplyBrowseQuery(&sized, BrowseQuery{Sort: "size", Order: "desc", Dirs: "mixed", Limit: 10})
		if sized.Folder.Children[0].Name != "big.mkv" {
			t.Fatalf("size=%v", namesOf(sized.Folder.Children))
		}
		ApplyBrowseQuery(&sized, BrowseQuery{Sort: "modified", Order: "asc", Dirs: "mixed", Limit: 10})
		if sized.Folder.Children[0].Name != "small.mkv" {
			t.Fatalf("modified=%v", namesOf(sized.Folder.Children))
		}
	})
}

func TestBrowse_PercentNameAndEscapingSymlink(t *testing.T) {
	t.Parallel()

	allure.Test(t, "browse keeps percent names and hides symlinks outside the root", func(a *allure.Context) {
		t := a.T()
		root := t.TempDir()
		outside := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "100%.txt"), []byte("a"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "a%2e"), []byte("b"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(root, "Show.S01"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("no"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "escape")); err != nil {
			t.Fatal(err)
		}

		svc, err := New(root)
		if err != nil {
			t.Fatal(err)
		}
		response, err := svc.Browse("")
		if err != nil {
			t.Fatalf("browse: %v", err)
		}
		names := map[string]Item{}
		for _, child := range response.Folder.Children {
			names[child.Name] = child
		}
		if _, ok := names["100%.txt"]; !ok {
			t.Fatalf("missing percent file: %v", namesOf(response.Folder.Children))
		}
		if _, ok := names["a%2e"]; !ok {
			t.Fatalf("percent-encoded name was decoded: %v", namesOf(response.Folder.Children))
		}
		if _, ok := names["escape"]; ok {
			t.Fatal("symlink escaped the media root")
		}
		folder := names["Show.S01"]
		if folder.BaseName != "Show.S01" || folder.Extension != "" || folder.Kind != ItemKindFolder {
			t.Fatalf("folder=%+v", folder)
		}
		if names["100%.txt"].Extension != "txt" || names["100%.txt"].Kind != ItemKindDocument {
			t.Fatalf("percent file=%+v", names["100%.txt"])
		}
	})
}

func namesOf(items []Item) []string {
	names := make([]string, len(items))
	for index, item := range items {
		names[index] = item.Name
	}

	return names
}
