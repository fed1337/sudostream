package mediafs

import "strings"

const (
	// ItemKindFolder is a directory.
	ItemKindFolder = "folder"
	// ItemKindVideo is a video file.
	ItemKindVideo = "video"
	// ItemKindAudio is an audio file.
	ItemKindAudio = "audio"
	// ItemKindImage is an image file.
	ItemKindImage = "image"
	// ItemKindSubtitle is a subtitle file.
	ItemKindSubtitle = "subtitle"
	// ItemKindDocument is a text or document file.
	ItemKindDocument = "document"
	// ItemKindArchive is a compressed archive.
	ItemKindArchive = "archive"
	// ItemKindOther is any other file.
	ItemKindOther = "other"
)

// SplitBaseAndExt splits a file name into a base name and an extension without the dot.
// Compound tar archives stay together. Folders must not be passed here.
// A trailing dot (file.) yields an empty extension and the original base.
func SplitBaseAndExt(name string) (string, string) {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tar.zst"} {
		if strings.HasSuffix(lower, suffix) && len(name) > len(suffix) {
			return name[:len(name)-len(suffix)], suffix[1:]
		}
	}

	dot := strings.LastIndex(name, ".")
	if dot <= 0 || dot == len(name)-1 {
		return name, ""
	}

	return name[:dot], strings.ToLower(name[dot+1:])
}

// ItemKind classifies a browse entry from its dotted extension.
func ItemKind(isDir bool, dottedExt string) string {
	if isDir {
		return ItemKindFolder
	}
	lower := strings.ToLower(dottedExt)
	if IsVideoExtension(lower) {
		return ItemKindVideo
	}

	switch lower {
	case ".mp3", ".flac", ".aac", ".ogg", ".wav", ".m4a", ".opus", ".wma", ".aiff":
		return ItemKindAudio
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp", ".avif", ".heic", ".tif", ".tiff":
		return ItemKindImage
	case ".srt", ".ass", ".ssa", ".vtt", ".sub", ".idx":
		return ItemKindSubtitle
	case ".nfo", ".txt", ".pdf", ".md":
		return ItemKindDocument
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".bz2", ".xz", ".zst", ".tgz":
		return ItemKindArchive
	default:
		if strings.Contains(lower, ".tar.") {
			return ItemKindArchive
		}

		return ItemKindOther
	}
}
