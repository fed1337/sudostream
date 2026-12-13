package metadata

import (
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestDialogSchema_AVIKeepsSeasonInLibrary(t *testing.T) {
	t.Parallel()

	allure.Test(t, "metadata schema — AVI stores title and not season", func(a *allure.Context) {
		t := a.T()
		var title SchemaField
		for _, field := range Schema() {
			if field.Key == fieldTitle {
				title = field
			}
		}
		if !title.Editable || title.Group != schemaGroupDetails {
			t.Fatalf("title schema=%#v", title)
		}
		if !WritableKeys(SchemeAVI)[fieldTitle] {
			t.Fatal("AVI should store title")
		}
		if WritableKeys(SchemeAVI)[fieldSeason] {
			t.Fatal("AVI season stays in the library")
		}
		if len(WritableKeys(SchemeMPEGTS)) != 0 {
			t.Fatal("MPEG-TS has no writable tags")
		}
	})
}

func TestDifferingFileValues_TitleOverride(t *testing.T) {
	t.Parallel()

	allure.Test(t, "metadata dialog — file title is returned only when it differs", func(a *allure.Context) {
		t := a.T()
		fileTitle := "Batman.Begins.2005.1080p-GRP"
		edited := "Batman"
		episode := 1
		values := DifferingFileValues(
			VideoFields{Title: &fileTitle, Episode: &episode},
			VideoFields{Title: &edited, Episode: &episode},
		)
		got, _ := values[fieldTitle].(string)
		if got != fileTitle {
			t.Fatalf("file title=%#v", values[fieldTitle])
		}
		if _, ok := values[fieldEpisode]; ok {
			t.Fatalf("matching episode should be omitted: %#v", values)
		}
	})
}
