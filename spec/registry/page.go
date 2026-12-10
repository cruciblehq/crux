package registry

import (
	"net/url"
	"strconv"

	"github.com/cruciblehq/crux/utils/crex"
)

// Bounds of the number of items in one page of a list.
const (
	DefaultPageLimit = 100  // Items in a page whose limit is zero.
	MaxPageLimit     = 1000 // Most items a page can ask for.
)

// Selects one page of a list.
//
// Over HTTP, the fields are the [ParamCursor] and [ParamLimit] query
// parameters.
type Page struct {
	Cursor string // Where the page starts, as returned in the previous page; empty for the first page.
	Limit  int    // Most items in the page; zero for [DefaultPageLimit].
}

// Validates the page.
//
// The limit must be between zero and [MaxPageLimit]. The cursor is opaque, so
// only the registry that issued it can check it.
func (p Page) Validate() error {
	if p.Limit < 0 || p.Limit > MaxPageLimit {
		return crex.Newf(ErrInvalidPage, "page limit %d is not between 0 and %d", p.Limit, MaxPageLimit)
	}
	return nil
}

// Returns the query parameters that select the page.
//
// A field that is not set has no parameter.
func (p Page) query() url.Values {
	query := url.Values{}
	if p.Cursor != "" {
		query.Set(ParamCursor, p.Cursor)
	}
	if p.Limit != 0 {
		query.Set(ParamLimit, strconv.Itoa(p.Limit))
	}
	return query
}
