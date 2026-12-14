package metadata

import (
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestParseSearchQuery(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		raw     string
		tokens  []string
		phrases []string
		exclude []string
		season  int
		episode int
		coded   bool
	}{
		{name: "episode code", raw: "friends s01e05", tokens: []string{"friends"}, season: 1, episode: 5, coded: true},
		{name: "x code", raw: "1x05", season: 1, episode: 5, coded: true},
		{name: "phrase and exclude", raw: `"the one" friends -benefits`, tokens: []string{"friends"}, phrases: []string{"the one"}, exclude: []string{"benefits"}},
	} {
		allure.Test(t, "search query syntax — "+tc.name, func(a *allure.Context) {
			t := a.T()
			got := ParseSearchQuery(tc.raw)
			if !sameStrings(got.Tokens, tc.tokens) || !sameStrings(got.Phrases, tc.phrases) || !sameStrings(got.Exclude, tc.exclude) {
				t.Fatalf("parsed %+v", got)
			}
			if tc.coded {
				if got.Season == nil || got.Episode == nil || *got.Season != tc.season || *got.Episode != tc.episode {
					t.Fatalf("code %+v", got)
				}
			}
		})
	}
}

func sameStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}

	return true
}
