package metadata

import (
	"testing"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func TestFilterColumnsFrom_FoldsGenreAndPeople(t *testing.T) {
	t.Parallel()

	allure.Test(t, "filter columns fold genres and role-prefixed people", func(a *allure.Context) {
		t := a.T()
		height := 1080
		got := FilterColumnsFrom(Canonical{
			Genres: []string{"Comédie", "Comedy"},
			Height: &height,
			Cast:   []Person{{Name: "Matt LeBlanc"}},
			Crew:   []Person{{Name: "David Crane", Job: jobDirector}},
		})

		if !containsString(got.Genres, FoldSearchText("Comédie")) ||
			!containsString(got.Genres, FoldSearchText("Comedy")) {
			t.Fatalf("genres=%v", got.Genres)
		}
		if got.Height == nil || *got.Height != height {
			t.Fatalf("height=%v", got.Height)
		}
		if !containsString(got.People, personRoleCast+":"+FoldSearchText("Matt LeBlanc")) {
			t.Fatalf("people=%v", got.People)
		}
		if !containsString(got.People, jobDirector+":"+FoldSearchText("David Crane")) {
			t.Fatalf("people=%v", got.People)
		}
	})
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
