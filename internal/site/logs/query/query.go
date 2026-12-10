package query

import (
	"maps"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Search pairs the repository query with the time selection shown in the browser.
type Search struct {
	// Time describes the applied bounds and the browser's next search window.
	Time timerange.Selection

	// filters is the validated search sent to the log repository.
	filters storage.Query

	// KeepExactBounds preserves the applied start and end on reload.
	KeepExactBounds bool
}

// Parse binds the Logs form and resolves its time selection against now.
func Parse(form url.Values, now time.Time, maxRange time.Duration) (Search, error) {
	search, form := submittedSearch(form)
	if size := form.Get("page_size"); !strings.IsEmpty(size) {
		pageSize, err := strconv.Atoi(size)
		if err != nil {
			return Search{}, errors.Join(query.ErrInvalidQuery, err)
		}
		search.filters.PageSize = pageSize
	}
	selection, exact, err := timerange.ResolveForm(form, search.filters.PageToken, now, maxRange)
	if err != nil {
		return Search{}, errors.Join(query.ErrInvalidQuery, err)
	}
	search.Time, search.KeepExactBounds = selection, exact
	return search, nil
}

// RetrySearch keeps usable form controls after a timeout, defaulting malformed dates or page size.
func RetrySearch(form url.Values, now time.Time, maxRange time.Duration) Search {
	search, form := submittedSearch(form)
	selection, exact, err := timerange.ResolveForm(form, search.filters.PageToken, now, maxRange)
	if err != nil {
		selection = timerange.Default(now, maxRange)
	}
	search.Time, search.KeepExactBounds = selection, exact
	if value := form.Get("page_size"); !strings.IsEmpty(value) {
		size, err := strconv.Atoi(value)
		if err != nil {
			return search
		}
		search.filters.PageSize = size
	}
	return search
}

func submittedSearch(form url.Values) (Search, url.Values) {
	filters := storage.Query{
		Service: form.Get("service"), Instance: form.Get("instance"), Protocol: form.Get("protocol"),
		Severity: form.Get("severity"),
		Text:     form.Get("text"), TraceID: form.Get("trace_id"), PageToken: form.Get("page_token"),
	}
	if form.Get("clear_message") == "1" {
		filters.Text = strings.Empty
		form = maps.Clone(form)
		form.Del("start_utc")
		form.Del("end_utc")
	}
	return Search{filters: filters}, form
}

// Query returns the repository request with the applied filters and exact bounds.
func (s Search) Query() storage.Query {
	filters := s.filters
	filters.StartTime, filters.EndTime = s.Time.StartTime, s.Time.EndTime
	return filters
}

// ReloadURL opens the first page for the applied filters and time selection.
func (s Search) ReloadURL(maxRange time.Duration) string {
	if s.KeepExactBounds {
		return "/logs?" + s.snapshotValues().Encode()
	}
	values := s.filterValues()
	values.Set("window", s.Time.ReloadWindow(maxRange))
	return "/logs?" + values.Encode()
}

// InstancePicker offers IDs that logged during this search interval.
func (s Search) InstancePicker(ids []string) instances.Picker {
	return instances.New(ids, "/logs", s.filterValues(), s.Time)
}

// NextURL continues the current date range and filters with the repository's token.
// It returns an empty URL at exhaustion.
func (s Search) NextURL(token string) string {
	if strings.IsEmpty(token) {
		return strings.Empty
	}
	values := s.snapshotValues()
	values.Set("page_token", token)
	if !strings.IsEmpty(s.Time.SearchWindow) {
		values.Set("search_window", s.Time.SearchWindow)
	}
	return "/logs?" + values.Encode()
}

// BucketURL searches one activity bucket with the applied signal filters.
func (s Search) BucketURL(start, end time.Time) string {
	values := s.filterValues()
	timerange.Selection{StartTime: start, EndTime: end}.SetBounds(values)
	return "/logs?" + values.Encode()
}

// ActivityURL requests counts for the exact search independently of pagination.
func (s Search) ActivityURL() string {
	return "/logs/activity?" + s.snapshotValues().Encode()
}

// RelatedLogsURL searches the applied bounds with the row's trace ID. It returns
// an empty URL when the row has no usable trace ID.
func (s Search) RelatedLogsURL(traceID string) string {
	if !storage.IsTraceIDValid(traceID) {
		return strings.Empty
	}
	values := s.snapshotValues()
	values.Set("trace_id", traceID)
	return "/logs?" + values.Encode()
}

// TraceURL opens the retained trace and carries the log filters for the return link.
func (s Search) TraceURL(traceID string) string {
	if !storage.IsTraceIDValid(traceID) {
		return strings.Empty
	}
	values := s.snapshotValues()
	values.Set("trace_id", traceID)
	values.Set("from", "logs")
	return "/traces?" + values.Encode()
}

func (s Search) snapshotValues() url.Values {
	values := s.filterValues()
	values.Set("start_time", s.Time.StartTime.Format(time.RFC3339Nano))
	values.Set("end_time", s.Time.EndTime.Format(time.RFC3339Nano))
	return values
}

func (s Search) filterValues() url.Values {
	values := url.Values{}
	optionalValues := map[string]string{
		"service":  s.filters.Service,
		"instance": s.filters.Instance,
		"protocol": s.filters.Protocol,
		"severity": s.filters.Severity,
		"text":     s.filters.Text,
		"trace_id": s.filters.TraceID,
	}

	for name, value := range optionalValues {
		if !strings.IsEmpty(value) {
			values.Set(name, value)
		}
	}
	if s.filters.PageSize != 0 {
		values.Set("page_size", strconv.Itoa(s.filters.PageSize))
	}

	return values
}
