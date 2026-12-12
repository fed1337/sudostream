package metadata

import (
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestFieldRoundTrip_CoversEditableKeys(t *testing.T) {
	t.Parallel()

	allure.Test(t, "file round-trip covers every editable field", func(a *allure.Context) {
		t := a.T()
		for _, key := range EditableFieldKeys {
			if !fieldRoundTripped(key, VideoFields{}, VideoFields{}) {
				t.Fatalf("empty %s did not compare equal", key)
			}
		}

		title := "Batman"
		year := 2011
		episode := 5
		studio := "Studio"
		kept, libraryOnly := retainUnstoredFileFields(
			StoredOverride{},
			map[string]*jsonValue{
				fieldTitle:   {raw: title},
				fieldYear:    {raw: "2011"},
				fieldEpisode: {raw: "5"},
				fieldStudio:  {raw: studio},
				fieldActors:  {raw: []any{"Actor"}},
			},
			VideoFields{
				Title:   &title,
				Year:    &year,
				Episode: &episode,
				Studio:  &studio,
				Actors:  []string{"Actor"},
			},
			VideoFields{Title: &title, Year: &year},
		)
		if kept.Title != nil || kept.Year != nil {
			t.Fatalf("round-tripped fields should be cleared, title=%#v year=%#v", kept.Title, kept.Year)
		}
		if kept.Episode == nil || *kept.Episode != episode {
			t.Fatalf("dropped episode: %#v", kept.Episode)
		}
		if kept.Studio == nil || *kept.Studio != studio {
			t.Fatalf("dropped studio: %#v", kept.Studio)
		}
		if len(kept.Actors) != 1 || kept.Actors[0] != "Actor" {
			t.Fatalf("dropped actors: %#v", kept.Actors)
		}
		if len(libraryOnly) != 3 ||
			libraryOnly[0] != fieldActors ||
			libraryOnly[1] != fieldEpisode ||
			libraryOnly[2] != fieldStudio {
			t.Fatalf("library_only: %#v", libraryOnly)
		}
	})
}
