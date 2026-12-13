package metadata

import (
	"bytes"
	"encoding/binary"
	"os"
	"reflect"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func mp4TestBox(kind, body string) string {
	return string(binary.BigEndian.AppendUint32(nil, uint32(8+len(body)))) + kind + body
}

func mp4TestFreeform(mean, name, data string) string {
	return mp4TestBox("----", mp4TestBox("data", "\x00\x00\x00\x01\x00\x00\x00\x00"+data)+mp4TestBox("name", "\x00\x00\x00\x00"+name)+mp4TestBox("mean", "\x00\x00\x00\x00"+mean))
}

func TestNativeMP4(t *testing.T) {
	t.Parallel()
	allure.Test(t, "Apple movie freeform atoms preserve ordered credits and certification", func(a *allure.Context) {
		t := a.T()
		plist, err := os.ReadFile("testdata/native_mp4/movie.plist")
		if err != nil {
			t.Fatal(err)
		}
		const apple = "com.apple.iTunes"
		tags := mp4TestFreeform(apple, "iTunMOVI", string(plist)) + mp4TestFreeform(apple, "iTunEXTC", "mpaa|PG-13|300|") + mp4TestFreeform("unrelated", "iTunEXTC", "mpaa|R|400|") + mp4TestFreeform(apple, "iTunMOVI", "<plist>")
		file := mp4TestBox("moov", mp4TestBox("udta", mp4TestBox("meta", "\x00\x00\x00\x00"+mp4TestBox("ilst", tags))))
		got, err := ReadNativeMP4(bytes.NewReader([]byte(file)))
		if err != nil {
			t.Fatal(err)
		}
		rating := "PG-13"
		want := Canonical{Cast: []Person{{Name: "Ana", Character: "Pilot"}, {Name: "Bo", Character: "Chief"}, {Name: "Cy", Character: "Guard"}}, Crew: []Person{{Name: "A & B", Job: jobDirector}, {Name: "W", Job: jobWriter}, {Name: "P", Job: jobProducer}}, Studios: []string{"Studio"}, ContentRating: &rating}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("unexpected native fields: %+v", got)
		}
	})
}
