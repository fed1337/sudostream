package metadata

import (
	"path/filepath"
	"strings"
	"sudoStream/internal/access"
)

// FilenameCanonical is the filename layer for one library path.
func FilenameCanonical(libraryType access.LibraryType, relPath string) Canonical {
	switch libraryType {
	case access.LibraryTypeFilm:
		return filmFilename(relPath)
	case access.LibraryTypeSeries:
		return seriesFilename(relPath)
	case access.LibraryTypeMusic, access.LibraryTypePhotos, access.LibraryTypeOther:
		return Canonical{}
	default:
		return Canonical{}
	}
}

func filmFilename(relPath string) Canonical {
	identity := ParseFilmIdentity(relPath)
	canon := Canonical{SchemaVersion: canonicalSchemaVersion}
	if identity.Title != "" {
		title := identity.Title
		canon.Title = &title
	}
	canon.Year = identity.Year

	return canon
}

func seriesFilename(relPath string) Canonical {
	identity := ParseSeriesIdentity(relPath)
	canon := Canonical{SchemaVersion: canonicalSchemaVersion}
	if identity.Show != "" {
		show := identity.Show
		canon.Show = &show
	}
	canon.Season = identity.Season
	canon.Episode = identity.Episode
	canon.EpisodeEnd = identity.EpisodeEnd
	canon.AbsoluteEpisode = identity.AbsoluteEpisode
	if identity.EpisodeTitle != "" {
		title := identity.EpisodeTitle
		canon.EpisodeTitle = &title
	}
	if identity.AirDate != "" {
		airDate := identity.AirDate
		canon.AirDate = &airDate
	}
	canon.Part = identity.Part
	canon.PartTotal = identity.PartTotal
	if identity.Edition != "" {
		edition := identity.Edition
		canon.Edition = &edition
	}
	if identity.ExtraKind != "" {
		kind := identity.ExtraKind
		canon.ExtraKind = &kind
	}

	return canon
}

//nolint:mnd // regexp capture groups
func parseAirDate(basename string) string {
	match := airDatePattern.FindStringSubmatch(basename)
	if len(match) < 2 {
		return ""
	}

	return match[1]
}

//nolint:mnd // regexp capture groups
func parsePart(basename string) (*int, *int) {
	if match := partOfPattern.FindStringSubmatch(basename); len(match) == 3 {
		return atoiPtr(match[1]), atoiPtr(match[2])
	}
	if match := partPattern.FindStringSubmatch(basename); len(match) == 2 {
		return atoiPtr(match[1]), nil
	}

	return nil, nil
}

//nolint:mnd // regexp capture groups
func parseEdition(basename string) string {
	if match := editionBracePattern.FindStringSubmatch(basename); len(match) == 2 {
		return strings.TrimSpace(match[1])
	}
	if match := editionWordPattern.FindString(basename); match != "" {
		return strings.TrimSpace(match)
	}

	return ""
}

func parseExtraKind(relPath, basename string) string {
	parent := strings.ToLower(filepath.Base(filepath.Dir(relPath)))
	if kind, ok := extraFolderKinds[parent]; ok {
		return kind
	}
	if trailerSuffixPattern.MatchString(basename) {
		return "trailer"
	}

	return ""
}
