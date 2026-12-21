package filter

import (
	"strconv"

	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/einblick/v3/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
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

	// Source restricts the search to one exact CloudEvents source.
	Source string

	// Type matches the full event type, including any version suffix.
	Type string

	// Subject matches the producer's exact subject identifier.
	Subject string

	// ID matches the event identifier across all sources unless a source is selected.
	ID string

	// token continues the current search after the previous page.
	token string

	// PageSize limits the results per page. Zero uses the configured maximum.
	PageSize int

	// KeepExactBounds preserves the applied start and end times on reload.
	KeepExactBounds bool
}

// Parse binds the Events search, preserving usable controls for a timeout retry.
func Parse(form url.Values, now time.Time, maxRange time.Duration) (Search, error) {
	token := form.Get("page_token")
	selection, exact, dateErr := timerange.ResolveForm(form, token, now, maxRange)
	if dateErr != nil {
		selection = timerange.Default(now, maxRange)
	}

	search := Search{
		Selection: selection, KeepExactBounds: exact,
		ServiceName: form.Get("service"), Environment: form.Get("environment"), token: token,
		Source: form.Get("source"), Type: form.Get("type"), Subject: form.Get("subject"), ID: form.Get("id"),
	}
	if value := form.Get("page_size"); !strings.IsEmpty(value) {
		size, err := strconv.Atoi(value)
		if err != nil {
			return search, errors.Join(query.ErrInvalidQuery, err)
		}

		search.PageSize = size
	}
	if dateErr != nil {
		return search, errors.Join(query.ErrInvalidQuery, dateErr)
	}
	return search, nil
}

// Query returns the repository request using the applied interval.
func (s Search) Query() storage.Query {
	return storage.Query{
		StartTime: s.StartTime, EndTime: s.EndTime, Service: s.ServiceName,
		Source: s.Source, Type: s.Type, Subject: s.Subject, ID: s.ID,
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
	return strings.Concat("/events?", values.Encode())
}

// BucketURL searches an exact interval with the applied event filters.
func (s Search) BucketURL(start, end time.Time) string {
	values := s.values()
	selection := timerange.Selection{StartTime: start, EndTime: end}
	selection.SetExactBounds(values)
	return strings.Concat("/events?", values.Encode())
}

// NextURL preserves the exact filters and interval while continuing the results.
func (s Search) NextURL(token string) string {
	if strings.IsEmpty(token) {
		return strings.Empty
	}
	values := s.values()
	s.SetBounds(values)
	values.Set("page_token", token)
	return strings.Concat("/events?", values.Encode())
}

func (s Search) values() url.Values {
	values := url.Values{}
	if !strings.IsEmpty(s.ServiceName) {
		values.Set("service", s.ServiceName)
	}
	if !strings.IsEmpty(s.Environment) {
		values.Set("environment", s.Environment)
	}
	for key, value := range map[string]string{"source": s.Source, "type": s.Type, "subject": s.Subject, "id": s.ID} {
		if !strings.IsEmpty(value) {
			values.Set(key, value)
		}
	}
	if s.PageSize != 0 {
		values.Set("page_size", strconv.Itoa(s.PageSize))
	}
	return values
}
