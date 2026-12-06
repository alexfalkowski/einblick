// Package instances builds exact instance-filter links for the signal search pages.
package instances

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/net/url"
)

// Picker offers reporting IDs for the applied service and time range.
type Picker struct {
	// ClearURL removes the instance while preserving the other applied filters.
	ClearURL string
	// Options contains the links in the signal repository's reporting order.
	Options []Option
}

// Option links to the same search for one exact instance ID.
type Option struct {
	// ID is the resource's service.instance.id.
	ID string
	// URL applies this ID and starts at the first page of results.
	URL string
}

// New builds links using the page's own filter values and exact displayed interval.
// The caller supplies a fresh values map for this picker.
func New(ids []string, path string, values url.Values, selection timerange.Selection) Picker {
	selection.SetBounds(values)
	values.Del("instance")
	picker := Picker{ClearURL: path + "?" + values.Encode(), Options: make([]Option, len(ids))}
	for i, id := range ids {
		values.Set("instance", id)
		picker.Options[i] = Option{ID: id, URL: path + "?" + values.Encode()}
	}
	return picker
}
