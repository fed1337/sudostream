package mediafs

// DefaultPageLimit is the API default page size (catalog tiles / browse rows).
const DefaultPageLimit = 28

// MaxPageLimit caps limit query params.
const MaxPageLimit = 100

// PageOpts holds limit/offset query values before normalization.
type PageOpts struct {
	Limit  int
	Offset int
}

// PageMeta is returned with paginated list responses.
type PageMeta struct {
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// NormalizePageOpts clamps limit/offset to API rules.
func NormalizePageOpts(opts PageOpts) PageOpts {
	if opts.Limit <= 0 {
		opts.Limit = DefaultPageLimit
	}
	if opts.Limit > MaxPageLimit {
		opts.Limit = MaxPageLimit
	}
	if opts.Offset < 0 {
		opts.Offset = 0
	}

	return opts
}
