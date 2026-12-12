package metadata

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// SearchFoldVersion is the FoldSearchText generation stored on media_metadata.
// Bump it when the fold changes so startup backfill rewrites search_document.
const SearchFoldVersion = 1

// FoldSearchText folds text for search indexing and queries.
// Display strings are never passed through this function.
//
// Lower-case, then a small map for letters NFKD does not split, then NFKD
// and drop combining marks. Cyrillic й is kept: NFKD would turn it into и.
func FoldSearchText(value string) string {
	if value == "" {
		return ""
	}

	var builder strings.Builder
	builder.Grow(len(value))

	for _, r := range strings.ToLower(value) {
		if folded, ok := foldSearchSpecial(r); ok {
			builder.WriteString(folded)

			continue
		}

		decomposed := norm.NFKD.String(string(r))
		for _, dr := range decomposed {
			if unicode.Is(unicode.Mn, dr) {
				continue
			}

			builder.WriteRune(dr)
		}
	}

	return builder.String()
}

// Letters NFKD does not split, plus й which must not become и.
var foldSearchSpecials = map[rune]string{
	'ß': "ss",
	'æ': "ae",
	'œ': "oe",
	'ø': "o",
	'ł': "l",
	'đ': "d",
	'þ': "th",
	'ё': "е",
	'й': "й",
}

func foldSearchSpecial(runeValue rune) (string, bool) {
	folded, ok := foldSearchSpecials[runeValue]

	return folded, ok
}
