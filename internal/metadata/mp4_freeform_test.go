package metadata

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestCarryMP4Freeform(t *testing.T) {
	t.Parallel()

	const plist = `<plist><dict><key>cast</key><array><dict><key>name</key><string>Ana</string>` +
		`<key>character</key><string>Pilot</string></dict></array></dict></plist>`
	freeform := mp4TestFreeform("com.apple.iTunes", "iTunMOVI", plist) +
		mp4TestFreeform("com.apple.iTunes", "iTunEXTC", "mpaa|PG-13|300|")
	ilst := func(items string) string {
		return mp4TestBox("udta", mp4TestBox("meta", "\x00\x00\x00\x00"+mp4TestBox("ilst", items)))
	}
	head := mp4TestBox("ftyp", "isom\x00\x00\x00\x00") + mp4TestBox("mdat", "media")
	source := head + mp4TestBox("moov", mp4TestBox("mvhd", "x")+ilst(freeform))
	title := mp4TestBox("\xa9nam", mp4TestBox("data", "\x00\x00\x00\x01\x00\x00\x00\x00New"))

	for _, tc := range []struct {
		name    string
		source  string
		dst     string
		wantErr bool
		wantNil bool
	}{
		{name: "appends to the existing ilst", source: source, dst: head + mp4TestBox("moov", mp4TestBox("mvhd", "x")+ilst(title))},
		{name: "creates udta, meta, and ilst", source: source, dst: head + mp4TestBox("moov", mp4TestBox("mvhd", "x"))},
		{name: "moov before mdat is refused", source: source, dst: mp4TestBox("moov", mp4TestBox("mvhd", "x")) + mp4TestBox("mdat", "media"), wantErr: true},
		{name: "source without freeform atoms is a no-op", source: head + mp4TestBox("moov", ilst(title)), dst: head + mp4TestBox("moov", mp4TestBox("mvhd", "x")), wantNil: true},
	} {
		allure.Test(t, "mp4 freeform carry — "+tc.name, func(a *allure.Context) {
			t := a.T()
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "a.mp4"), filepath.Join(dir, "b.mp4")
			if err := os.WriteFile(src, []byte(tc.source), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dst, []byte(tc.dst), 0o600); err != nil {
				t.Fatal(err)
			}
			err := carryMP4Freeform(src, dst)
			if tc.wantErr {
				if !errors.Is(err, ErrFileWriteFailed) {
					t.Fatalf("expected write failure, got %v", err)
				}

				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out, err := os.ReadFile(dst)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantNil {
				if string(out) != tc.dst {
					t.Fatal("destination changed")
				}

				return
			}
			chain, err := mp4IlstChain(bytes.NewReader(out))
			if err != nil || len(chain) != len(mp4IlstPath) || chain[0].Offset+chain[0].Size != uint64(len(out)) {
				t.Fatalf("box chain %+v err %v", chain, err)
			}
			got, err := ReadNativeMP4(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Cast) != 1 || got.Cast[0].Character != "Pilot" || got.ContentRating == nil || *got.ContentRating != "PG-13" {
				t.Fatalf("native fields after carry: %+v", got)
			}
		})
	}
}

func TestMP4FamilyPath(t *testing.T) {
	t.Parallel()

	allure.Test(t, "mp4 family covers mp4, m4v, and mov", func(a *allure.Context) {
		t := a.T()
		for path, want := range map[string]bool{"a.mp4": true, "a.M4V": true, "a.mov": true, "a.mkv": false, "a.avi": false} {
			if mp4FamilyPath(path) != want {
				t.Fatalf("%s: want %v", path, want)
			}
		}
	})
}
