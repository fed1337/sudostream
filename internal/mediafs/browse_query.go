package mediafs

import (
	"sort"
	"strings"
	"sudoStream/internal/textfold"
	"unicode"
)

const (
	// BrowseDefaultPageLimit is the files-list page size when limit is omitted.
	BrowseDefaultPageLimit = 100
	// BrowseMaxPageLimit is the largest files-list page.
	BrowseMaxPageLimit = 500

	browseSortName     = "name"
	browseSortExt      = "ext"
	browseSortKind     = "kind"
	browseSortSize     = "size"
	browseSortModified = "modified"
	browseDirsFirst    = "first"
	browseDirsMixed    = "mixed"
)

// FolderStats counts the filtered folder listing before paging.
type FolderStats struct {
	Folders int   `json:"folders"`
	Files   int   `json:"files"`
	Bytes   int64 `json:"bytes"`
}

// BrowseQuery is the files-list sort, filter, and page.
type BrowseQuery struct {
	Sort   string
	Order  string
	Dirs   string
	Q      string
	Kinds  []string
	Limit  int
	Offset int
}

// NormalizeBrowseQuery applies files-list defaults. It does not use the catalog page cap.
func NormalizeBrowseQuery(query BrowseQuery) BrowseQuery {
	switch query.Sort {
	case browseSortExt, browseSortKind, browseSortSize, browseSortModified:
	default:
		query.Sort = browseSortName
	}
	if query.Order != "desc" {
		query.Order = "asc"
	}
	if query.Dirs != browseDirsMixed {
		query.Dirs = browseDirsFirst
	}
	if query.Limit <= 0 {
		query.Limit = BrowseDefaultPageLimit
	}
	if query.Limit > BrowseMaxPageLimit {
		query.Limit = BrowseMaxPageLimit
	}
	if query.Offset < 0 {
		query.Offset = 0
	}
	query.Q = strings.TrimSpace(query.Q)

	return query
}

// ApplyBrowseQuery filters, sorts, and pages a browse listing.
// Call it after library ACL filtering so hidden rows never affect order or totals.
func ApplyBrowseQuery(response *BrowseResponse, query BrowseQuery) {
	if response == nil {
		return
	}

	query = NormalizeBrowseQuery(query)
	children := sortBrowseChildren(filterBrowseChildren(response.Folder.Children, query), query)
	response.FolderStats = folderStats(children)
	page, meta := sliceBrowse(children, query)
	response.Folder.Children = page
	response.Total = meta.Total
	response.Limit = meta.Limit
	response.Offset = meta.Offset
}

func filterBrowseChildren(children []Item, query BrowseQuery) []Item {
	kinds := make(map[string]struct{}, len(query.Kinds))
	for _, kind := range query.Kinds {
		kind = strings.TrimSpace(kind)
		if kind != "" {
			kinds[kind] = struct{}{}
		}
	}
	needle := textfold.Fold(query.Q)
	out := make([]Item, 0, len(children))
	for _, child := range children {
		if len(kinds) > 0 {
			if _, ok := kinds[child.Kind]; !ok {
				continue
			}
		}
		if needle != "" && !strings.Contains(textfold.Fold(child.Name), needle) {
			continue
		}
		out = append(out, child)
	}

	return out
}

func folderStats(children []Item) FolderStats {
	var stats FolderStats
	for _, child := range children {
		if child.IsDir {
			stats.Folders++

			continue
		}
		stats.Files++
		if child.Size > 0 {
			stats.Bytes += child.Size
		}
	}

	return stats
}

func sliceBrowse(children []Item, query BrowseQuery) ([]Item, PageMeta) {
	meta := PageMeta{Total: len(children), Limit: query.Limit, Offset: query.Offset}
	if query.Offset >= len(children) {
		return []Item{}, meta
	}
	end := min(query.Offset+query.Limit, len(children))

	return children[query.Offset:end], meta
}

func sortBrowseChildren(children []Item, query BrowseQuery) []Item {
	keys := make([]browseSortKey, len(children))
	order := make([]int, len(children))
	for index, child := range children {
		keys[index] = newBrowseSortKey(child)
		order[index] = index
	}
	desc := query.Order == "desc"
	dirsFirst := query.Dirs == browseDirsFirst

	// Keys are computed once. The comparator only reads them.
	sort.SliceStable(order, func(left, right int) bool {
		leftIndex := order[left]
		rightIndex := order[right]
		if dirsFirst && children[leftIndex].IsDir != children[rightIndex].IsDir {
			return children[leftIndex].IsDir
		}
		cmp := compareBrowseKey(keys[leftIndex], keys[rightIndex], query.Sort)
		if cmp == 0 {
			cmp = strings.Compare(children[leftIndex].Name, children[rightIndex].Name)
		}
		if cmp == 0 {
			cmp = strings.Compare(children[leftIndex].Path, children[rightIndex].Path)
		}
		if desc {
			return cmp > 0
		}

		return cmp < 0
	})

	sorted := make([]Item, len(children))
	for index, childIndex := range order {
		sorted[index] = children[childIndex]
	}

	return sorted
}

type browseSortKey struct {
	name     string
	ext      string
	kind     string
	size     int64
	modified string
}

func newBrowseSortKey(item Item) browseSortKey {
	return browseSortKey{
		name:     naturalFoldedKey(item.Name),
		ext:      textfold.Fold(item.Extension),
		kind:     item.Kind,
		size:     item.Size,
		modified: item.ModifiedAt,
	}
}

func compareBrowseKey(left, right browseSortKey, sort string) int {
	switch sort {
	case browseSortExt:
		return strings.Compare(left.ext, right.ext)
	case browseSortKind:
		return strings.Compare(left.kind, right.kind)
	case browseSortSize:
		return compareInt64(left.size, right.size)
	case browseSortModified:
		return strings.Compare(left.modified, right.modified)
	default:
		return strings.Compare(left.name, right.name)
	}
}

func compareInt64(left, right int64) int {
	switch {
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

func naturalFoldedKey(name string) string {
	folded := textfold.Fold(name)
	var builder strings.Builder
	builder.Grow(len(folded) + 8) //nolint:mnd // digit padding
	runes := []rune(folded)
	for index := 0; index < len(runes); {
		if !unicode.IsDigit(runes[index]) {
			builder.WriteRune(runes[index])
			index++

			continue
		}
		end := index
		for end < len(runes) && unicode.IsDigit(runes[end]) {
			end++
		}
		digits := string(runes[index:end])
		const pad = 8
		if len(digits) < pad {
			builder.WriteString(strings.Repeat("0", pad-len(digits)))
		}
		builder.WriteString(digits)
		index = end
	}

	return builder.String()
}
