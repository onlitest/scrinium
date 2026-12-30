package httpapi

import (
	"net/url"
	"strconv"
)

const (
	defaultPerPage = 50
	minPerPage     = 10
	maxPerPage     = 200
	maxPage        = 1_000_000
)

// Page is a page of a long list, from 1.
type Page struct {
	Number  int64
	PerPage int64
}

// Limit is the number of rows of the page.
func (p Page) Limit() int64 { return p.PerPage }

// Offset is the number of rows before the page.
func (p Page) Offset() int64 { return (p.Number - 1) * p.PerPage }

// List is the answer of a paged route; Total counts every page.
type List[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}

// ReadPage reads the parameters page and per_page.
func ReadPage(f Fields, query url.Values) Page {
	return Page{
		Number:  readInt(f, query, "page", 1, 1, maxPage),
		PerPage: readInt(f, query, "per_page", defaultPerPage, minPerPage, maxPerPage),
	}
}

func readInt(f Fields, query url.Values, name string, def, low, high int64) int64 {
	if !query.Has(name) {
		return def
	}
	n, err := strconv.ParseInt(query.Get(name), 10, 64)
	if err != nil || n < low || n > high {
		f.Add(name, "Must be a number between "+strconv.FormatInt(low, 10)+" and "+strconv.FormatInt(high, 10)+".")
		return def
	}
	return n
}
