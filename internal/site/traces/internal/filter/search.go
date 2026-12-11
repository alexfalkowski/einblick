package filter

import (
	"maps"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Search pairs the trace query with the browser time selection and lookup context.
type Search struct {
	logFilters url.Values

	// TraceID selects a lookup across services when present.
	TraceID string

	minDurationInput string
	selection        timerange.Selection
	filters          storage.Search
	keepExactBounds  bool
}

// Parse reads trace search inputs, preserving usable controls on validation errors.
func Parse(form url.Values, now time.Time, maxRange time.Duration) (Search, error) {
	selection, exact, dateErr := traceInterval(form, now, maxRange)
	if dateErr != nil {
		selection = timerange.Default(now, maxRange)
	}
	if exact {
		selection.SearchWindow = strings.Empty
	}

	bounds := storage.SearchBounds{PageToken: form.Get("page_token")}
	filters := storage.Search{
		SearchBounds: bounds,
		Service:      form.Get("service"), Instance: form.Get("instance"), Protocol: form.Get("protocol"),
		Operation: form.Get("operation"), Status: form.Get("status"), SpanSelection: storage.RootSpans,
	}
	search := Search{
		filters: filters, selection: selection, keepExactBounds: exact,
		logFilters: originatingLogs(form), TraceID: strings.ToLower(form.Get("trace_id")),
	}

	var sizeErr error
	if value := form.Get("page_size"); !strings.IsEmpty(value) {
		var size int
		size, sizeErr = strconv.Atoi(value)
		if sizeErr == nil {
			search.filters.PageSize = size
		}
	}
	search, durationErr := search.withMinDuration(form.Get("min_duration"))
	switch {
	case dateErr != nil:
		return search, errors.Join(query.ErrInvalidQuery, dateErr)
	case sizeErr != nil:
		return search, errors.Join(query.ErrInvalidQuery, sizeErr)
	default:
		return search, durationErr
	}
}

func traceInterval(form url.Values, now time.Time, maxRange time.Duration) (timerange.Selection, bool, error) {
	if strings.IsEmpty(form.Get("trace_id")) {
		return timerange.ResolveForm(form, form.Get("page_token"), now, maxRange)
	}
	selection, err := timerange.ResolveLookup(form, now, maxRange)
	return selection, true, err
}

func (s Search) withMinDuration(value string) (Search, error) {
	if strings.IsEmpty(value) {
		return s, nil
	}

	duration, err := time.ParseDuration(value)
	if err != nil || duration < 0 {
		return s, query.ErrInvalidQuery
	}

	s.minDurationInput = value
	s.filters.MinDurationNS = uint64(duration)
	return s, nil
}

// Query returns the repository search with the applied filters and exact bounds.
func (s Search) Query() storage.Search {
	filters := s.filters
	filters.StartTime, filters.EndTime = s.selection.StartTime, s.selection.EndTime
	return filters
}

// WithoutLookup returns the first-page search behind a trace lookup.
func (s Search) WithoutLookup() Search {
	s.TraceID, s.filters.PageToken = strings.Empty, strings.Empty
	return s
}

func originatingLogs(form url.Values) url.Values {
	if form.Get("from") != "logs" {
		return nil
	}
	values := url.Values{}
	for _, key := range []string{"severity", "text"} {
		if form.Has(key) {
			values.Set(key, form.Get(key))
		}
	}
	return values
}

// ReloadURL opens the first page for the current fixed scope or rolling window.
func (s Search) ReloadURL(maxRange time.Duration) string {
	if s.keepExactBounds {
		return tracesURL(s.exactValues())
	}
	values := s.values()
	values.Set("window", s.selection.ReloadWindow(maxRange))
	return tracesURL(values)
}

// NextURL continues with the same exact interval and filters.
func (s Search) NextURL(token string) string {
	if strings.IsEmpty(token) {
		return strings.Empty
	}
	values := s.exactValues()
	values.Set("page_token", token)
	if !strings.IsEmpty(s.selection.SearchWindow) {
		values.Set("search_window", s.selection.SearchWindow)
	}
	return tracesURL(values)
}

// Navigation carries the applied investigation context between views.
func (s Search) Navigation() timerange.Navigation {
	return s.selection.Navigation(s.filters.Service, s.filters.Protocol, s.filters.Instance)
}

// InstancePicker offers IDs that reported spans during this search interval.
func (s Search) InstancePicker(ids []string) instances.Picker {
	return instances.New(ids, "/traces", s.values(), s.selection)
}

// BucketURL searches one activity bucket with the applied signal filters.
func (s Search) BucketURL(start, end time.Time) string {
	values := s.values()

	selection := timerange.Selection{StartTime: start, EndTime: end}
	selection.SetBounds(values)

	return tracesURL(values)
}

// ActivityURL preserves the exact bounds and filters used by the chart.
func (s Search) ActivityURL() string {
	return "/traces/activity?" + s.exactValues().Encode()
}

// TraceURL opens a trace in the exact search context displayed in the results.
func (s Search) TraceURL(traceID string) string {
	values := s.exactValues()
	values.Set("trace_id", traceID)
	return tracesURL(values)
}

// BackURL returns to the exact search behind a trace lookup.
func (s Search) BackURL() string {
	return tracesURL(s.WithoutLookup().exactValues())
}

// RelatedLogsURL searches the applied bounds for logs correlated with the selected trace.
func (s Search) RelatedLogsURL() string {
	values := url.Values{
		"start_time": {s.selection.StartTime.Format(time.RFC3339Nano)},
		"end_time":   {s.selection.EndTime.Format(time.RFC3339Nano)},
		"trace_id":   {s.TraceID},
	}
	maps.Copy(values, s.logFilters)
	if s.logFilters != nil && s.filters.PageSize > 0 {
		values.Set("page_size", strconv.Itoa(s.filters.PageSize))
	}
	for key, value := range map[string]string{"service": s.filters.Service, "instance": s.filters.Instance, "protocol": s.filters.Protocol} {
		if !strings.IsEmpty(value) {
			values.Set(key, value)
		}
	}
	return "/logs?" + values.Encode()
}

func (s Search) exactValues() url.Values {
	values := s.values()
	values.Set("start_time", s.selection.StartTime.Format(time.RFC3339Nano))
	values.Set("end_time", s.selection.EndTime.Format(time.RFC3339Nano))
	return values
}

func (s Search) values() url.Values {
	values := url.Values{}
	if !strings.IsEmpty(s.TraceID) && s.logFilters != nil {
		maps.Copy(values, s.logFilters)
		values.Set("from", "logs")
	}
	optional := map[string]string{
		"service":   s.filters.Service,
		"instance":  s.filters.Instance,
		"protocol":  s.filters.Protocol,
		"operation": s.filters.Operation,
		"trace_id":  s.TraceID,
		"status":    s.filters.Status,
	}
	for key, value := range optional {
		if !strings.IsEmpty(value) {
			values.Set(key, value)
		}
	}
	if !strings.IsEmpty(s.minDurationInput) {
		//nolint:gosec // withMinDuration sets MinDurationNS from a nonnegative time.Duration.
		values.Set("min_duration", time.Duration(s.filters.MinDurationNS).String())
	}
	if s.filters.PageSize > 0 {
		values.Set("page_size", strconv.Itoa(s.filters.PageSize))
	}
	return values
}

func tracesURL(values url.Values) string {
	return "/traces?" + values.Encode()
}
