package metadata

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	searchSeasonEpisode = regexp.MustCompile(`(?i)^s(\d{1,3})e(\d{1,4})$`)
	searchXEpisode      = regexp.MustCompile(`(?i)^(\d{1,3})x(\d{1,4})$`)
)

// ParsedSearch is a user query split into match tokens, phrases, exclusions, and an episode code.
type ParsedSearch struct {
	Tokens  []string
	Phrases []string
	Exclude []string
	Season  *int
	Episode *int
}

// Searchable reports whether the query selects any rows.
func (parsed ParsedSearch) Searchable() bool {
	return len(parsed.Tokens) > 0 || len(parsed.Phrases) > 0 || parsed.Season != nil || parsed.Episode != nil
}

// ParseSearchQuery reads tokens, "phrases", -exclusions, and s01e05 / 1x05 codes.
func ParseSearchQuery(raw string) ParsedSearch {
	var parsed ParsedSearch
	seen := map[string]struct{}{}
	rest := strings.TrimSpace(raw)
	for rest != "" {
		rest = trimSearchGap(rest)
		if rest == "" {
			break
		}
		if strings.HasPrefix(rest, `"`) {
			phrase, next := readQuoted(rest)
			rest = next
			addSearchPhrase(&parsed, phrase)

			continue
		}
		rest = takeSearchToken(&parsed, rest, seen)
	}

	return parsed
}

func takeSearchToken(parsed *ParsedSearch, rest string, seen map[string]struct{}) string {
	exclude := false
	if strings.HasPrefix(rest, "-") {
		next, _ := utf8.DecodeRuneInString(rest[1:])
		if !isSearchGap(next) {
			exclude = true
			rest = rest[1:]
		}
	}
	token, next := readSearchToken(rest)
	if token == "" {
		return next
	}
	if !exclude {
		if season, episode, ok := episodeCode(token); ok {
			parsed.Season = &season
			parsed.Episode = &episode

			return next
		}
	}
	folded := normalizeSearchText(token)
	if folded == "" {
		return next
	}
	if _, exists := seen[folded]; exists {
		return next
	}
	seen[folded] = struct{}{}
	if exclude {
		parsed.Exclude = append(parsed.Exclude, folded)

		return next
	}
	parsed.Tokens = append(parsed.Tokens, folded)

	return next
}

func addSearchPhrase(parsed *ParsedSearch, phrase string) {
	folded := normalizeSearchText(phrase)
	if folded == "" {
		return
	}
	parsed.Phrases = append(parsed.Phrases, folded)
}

func readQuoted(raw string) (string, string) {
	end := strings.IndexByte(raw[1:], '"')
	if end < 0 {
		return raw[1:], ""
	}

	return raw[1 : end+1], raw[end+2:]
}

func readSearchToken(raw string) (string, string) {
	index := 0
	for index < len(raw) {
		runeValue, size := utf8.DecodeRuneInString(raw[index:])
		if isSearchGap(runeValue) {
			break
		}
		index += size
	}

	return raw[:index], raw[index:]
}

func trimSearchGap(raw string) string {
	index := 0
	for index < len(raw) {
		runeValue, size := utf8.DecodeRuneInString(raw[index:])
		if runeValue == '-' {
			break
		}
		if !isSearchGap(runeValue) {
			break
		}
		index += size
	}

	return raw[index:]
}

func isSearchGap(runeValue rune) bool {
	return unicode.IsSpace(runeValue) || runeValue == '.' || runeValue == '_' ||
		runeValue == '-' || runeValue == '[' || runeValue == ']' || runeValue == '{' || runeValue == '}'
}

func episodeCode(token string) (int, int, bool) {
	match := searchSeasonEpisode.FindStringSubmatch(token)
	if match == nil {
		match = searchXEpisode.FindStringSubmatch(token)
	}
	if match == nil {
		return 0, 0, false
	}
	season, seasonErr := strconv.Atoi(match[1])
	episode, episodeErr := strconv.Atoi(match[2])
	if seasonErr != nil || episodeErr != nil {
		return 0, 0, false
	}

	return season, episode, true
}
