// Package picker builds exact filter links for the signal search pages.
package picker

import (
	"maps"

	"github.com/alexfalkowski/einblick/v3/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// New builds links using the page's own filter values and exact displayed interval.
func New(name string, options []string, path string, filters url.Values, selection timerange.Selection) Links {
	values := maps.Clone(filters)
	selection.SetBounds(values)
	values.Del(name)
	clearURL := strings.Concat(path, "?", values.Encode())

	links := Links{ClearURL: clearURL, Options: make([]Option, len(options))}
	for i, value := range options {
		values.Set(name, value)
		optionURL := strings.Concat(path, "?", values.Encode())
		links.Options[i] = Option{Value: value, URL: optionURL}
	}
	return links
}

// Links offers choices for one filter in the applied search.
type Links struct {
	// ClearURL removes the filter while preserving the other applied filters.
	ClearURL string
	// Options contains the links in the repository's reporting order.
	Options []Option
}

// Option links to the same search for one exact filter value.
type Option struct {
	// Value is the reported instance ID or operation name.
	Value string
	// URL applies this value and starts at the first page of results.
	URL string
}
