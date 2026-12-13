package metadata

// Search weight letters. Comment is intentionally absent.
const (
	searchWeightA = "A"
	searchWeightB = "B"
	searchWeightC = "C"
	searchWeightD = "D"

	jobDirector = "director"
	jobWriter   = "writer"
	jobProducer = "producer"
)

// FieldDef is one canonical key. Search weights and the editable set live here.
type FieldDef struct {
	Key      string
	Weight   string
	Editable bool
}

// Registry is the canonical key list. Search reads weights from it.
//
//nolint:goconst // keys are the canonical JSON names
func Registry() []FieldDef {
	return []FieldDef{
		{Key: "title", Weight: searchWeightA, Editable: true},
		{Key: "sort_title", Weight: searchWeightA, Editable: true},
		{Key: "original_title", Weight: searchWeightA, Editable: true},
		{Key: "show", Weight: searchWeightA, Editable: true},
		{Key: "episode_title", Weight: searchWeightB, Editable: true},
		{Key: "cast", Weight: searchWeightC},
		{Key: "crew", Weight: searchWeightC},
		{Key: "genres", Weight: searchWeightC, Editable: true},
		{Key: "keywords", Weight: searchWeightC},
		{Key: "studios", Weight: searchWeightC, Editable: true},
		{Key: "year", Weight: searchWeightC, Editable: true},
		{Key: "ids", Weight: searchWeightC},
		{Key: "description", Weight: searchWeightD, Editable: true},
		{Key: "synopsis", Weight: searchWeightD},
		{Key: "season", Editable: true},
		{Key: "episode", Editable: true},
		{Key: "release_date", Editable: true},
		{Key: "composer", Editable: true},
		{Key: "comment"},
	}
}

// FieldWeight returns the search weight letter for a canonical key, or empty.
func FieldWeight(key string) string {
	for _, field := range Registry() {
		if field.Key == key {
			return field.Weight
		}
	}

	return ""
}
