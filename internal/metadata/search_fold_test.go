package metadata

import (
	"strings"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestFoldSearchText(t *testing.T) {
	t.Parallel()

	allure.Test(t, "search text fold", func(a *allure.Context) {
		t := a.T()

		cases := []struct {
			name string
			in   string
			want string
		}{
			{name: "ascii", in: "cafe", want: "cafe"},
			{name: "accented capital", in: "Café", want: "cafe"},
			{name: "accented lower", in: "café", want: "cafe"},
			{name: "all caps accent", in: "CAFÉ", want: "cafe"},
			{name: "amelie", in: "Amélie", want: "amelie"},
			{name: "eszett", in: "Straße", want: "strasse"},
			{name: "yo", in: "Ёлки", want: "елки"},
			{name: "short i kept", in: "Йорк", want: "йорк"},
			{name: "i stays i", in: "Иорк", want: "иорк"},
			{name: "ae", in: "Æon", want: "aeon"},
			{name: "oe", in: "œuvre", want: "oeuvre"},
			{name: "oslash", in: "Øl", want: "ol"},
			{name: "lstroke", in: "Łódź", want: "lodz"},
			{name: "dstroke", in: "Đ", want: "d"},
			{name: "thorn", in: "Þór", want: "thor"},
			{name: "cjk", in: "中文", want: "中文"},
			{name: "empty", in: "", want: ""},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				got := FoldSearchText(tc.in)
				if got != tc.want {
					t.Fatalf("FoldSearchText(%q)=%q want %q", tc.in, got, tc.want)
				}
				if again := FoldSearchText(got); again != got {
					t.Fatalf("fold not idempotent: %q -> %q", got, again)
				}
			})
		}

		if FoldSearchText("й") == FoldSearchText("и") {
			t.Fatal("й and и must stay distinct")
		}
	})
}

func TestBuildSearchDocument_FoldsAccents(t *testing.T) {
	t.Parallel()

	allure.Test(t, "search document and query fold café the same way", func(a *allure.Context) {
		t := a.T()
		title := "Café de Flore"
		document := BuildSearchDocument("films/clip.mkv", VideoFields{Title: &title}, VideoFields{})
		if strings.Contains(document, "é") || strings.Contains(document, "É") {
			t.Fatalf("document stored accents: %q", document)
		}
		if !strings.Contains(document, "cafe") || !strings.Contains(document, "flore") {
			t.Fatalf("document missing folded title: %q", document)
		}

		for _, raw := range []string{"cafe", "Café", "café", "CAFÉ"} {
			tokens := NormalizeSearchQuery(raw)
			if len(tokens) != 1 || tokens[0] != "cafe" {
				t.Fatalf("NormalizeSearchQuery(%q)=%v", raw, tokens)
			}
		}

		phrase := NormalizeSearchQuery("Café_de_Flore")
		if len(phrase) != 3 || phrase[0] != "cafe" || phrase[1] != "de" || phrase[2] != "flore" {
			t.Fatalf("punctuation query: %v", phrase)
		}
	})
}
