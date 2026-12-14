// Package textfold folds strings for search and natural sort.
// Display strings are never passed through Fold.
package textfold

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Fold lower-cases, maps letters NFKD does not split, then drops combining marks.
// Cyrillic й is kept: NFKD would turn it into и.
func Fold(value string) string {
	if value == "" {
		return ""
	}

	var builder strings.Builder
	builder.Grow(len(value))

	for _, r := range strings.ToLower(value) {
		if folded, ok := foldSpecial(r); ok {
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
var foldSpecials = map[rune]string{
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

func foldSpecial(runeValue rune) (string, bool) {
	folded, ok := foldSpecials[runeValue]

	return folded, ok
}
