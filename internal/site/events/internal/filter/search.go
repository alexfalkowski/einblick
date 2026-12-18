package filter

import (
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Search holds the applied filters and shared time controls for Events.
type Search struct {
	// Selection holds the applied interval and the preset for the next search.
	timerange.Selection

	// ServiceName matches the event's service exactly. An empty value includes all services.
	ServiceName string

	// Environment matches the environment ID exactly. An empty value includes all environments.
	Environment string

	// token continues the current search after the previous page.
	token string

	// PageSize limits the results per page. Zero uses the configured maximum.
	PageSize int

	// KeepExactBounds preserves the applied start and end times on reload.
	KeepExactBounds bool
}

// Parse binds the Events search and resolves exact or rolling time bounds.
func Parse(form url.Values, now time.Time, maxRange time.Duration) (Search, error) {
	search := Search{
		ServiceName: form.Get("service"), Environment: form.Get("environment"), token: form.Get("page_token"),
	}
	if value := form.Get("page_size"); !strings.IsEmpty(value) {
		size, err := strconv.Atoi(value)
		if err != nil {
			return Search{}, errors.Join(query.ErrInvalidQuery, err)
		}

		search.PageSize = size
	}

	selection, exact, err := timerange.ResolveForm(form, search.token, now, maxRange)
	if err != nil {
		return Search{}, errors.Join(query.ErrInvalidQuery, err)
	}

	search.Selection, search.KeepExactBounds = selection, exact
	return search, nil
}

// Query returns the repository request using the applied interval.
func (s Search) Query() storage.Query {
	return storage.Query{
		StartTime: s.StartTime, EndTime: s.EndTime, Service: s.ServiceName,
		Environment: s.Environment, PageSize: s.PageSize, PageToken: s.token,
	}
}

// ReloadURL starts a fresh search for the same filters and time selection.
func (s Search) ReloadURL(maxRange time.Duration) string {
	values := s.values()
	if s.KeepExactBounds {
		s.SetBounds(values)
	} else {
		values.Set("window", s.ReloadWindow(maxRange))
	}
	return "/events?" + values.Encode()
}

// NextURL preserves the exact filters and interval while continuing the results.
func (s Search) NextURL(token string) string {
	if strings.IsEmpty(token) {
		return strings.Empty
	}
	values := s.values()
	s.SetBounds(values)
	values.Set("page_token", token)
	return "/events?" + values.Encode()
}

func (s Search) values() url.Values {
	values := url.Values{}
	if !strings.IsEmpty(s.ServiceName) {
		values.Set("service", s.ServiceName)
	}
	if !strings.IsEmpty(s.Environment) {
		values.Set("environment", s.Environment)
	}
	if s.PageSize != 0 {
		values.Set("page_size", strconv.Itoa(s.PageSize))
	}
	return values
}
