package metadata

import (
	"strings"
	"sudoStream/internal/access"
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestBuildSearchIndex_Weights(t *testing.T) {
	t.Parallel()

	show := "Friends"
	episodeTitle := "The One with the Prom Video"
	description := "The friends argue about a video."
	allure.Test(t, "search index weights titles above episode text", func(a *allure.Context) {
		t := a.T()
		index := BuildSearchIndex(
			access.LibraryTypeSeries,
			"shows/Friends/Friends.S01E22.mkv",
			VideoFields{Show: &show, EpisodeTitle: &episodeTitle, Description: &description},
			VideoFields{},
		)
		if index.Kind != SearchKindSeriesEpisode {
			t.Fatalf("kind=%s", index.Kind)
		}
		if index.Title != "friends" {
			t.Fatalf("title=%q", index.Title)
		}
		if !strings.Contains(index.WeightA, "friends") {
			t.Fatalf("weight A=%q", index.WeightA)
		}
		if strings.Contains(index.WeightA, "prom") {
			t.Fatalf("episode title leaked into weight A: %q", index.WeightA)
		}
		if !strings.Contains(index.WeightB, "prom") {
			t.Fatalf("weight B=%q", index.WeightB)
		}
		if !strings.Contains(index.EpisodeTitle, "prom") {
			t.Fatalf("episode title=%q", index.EpisodeTitle)
		}
		if !strings.Contains(index.EpisodeBody, "argue") {
			t.Fatalf("episode body=%q", index.EpisodeBody)
		}
		if strings.Contains(index.WeightA, "argue") {
			t.Fatalf("description leaked into weight A: %q", index.WeightA)
		}
	})
}

func TestSearchTSQuery_PrefixAnd(t *testing.T) {
	t.Parallel()

	allure.Test(t, "search tsquery is a simple prefix AND", func(a *allure.Context) {
		t := a.T()
		got := SearchTSQuery([]string{"cafe", "de", "bad'quote"})
		if got != "cafe:* & de:* & badquote:*" {
			t.Fatalf("tsquery=%q", got)
		}
	})
}
