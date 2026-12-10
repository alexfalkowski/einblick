package model

import (
	"maps"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Filters binds the browser form to the repository operations and the shared time controls.
type Filters struct {
	// logFilters restores the originating Logs search when following a correlation link.
	logFilters url.Values
	// minDuration is the canonical duration used in search links.
	minDuration string
	// TraceID selects a lookup across services when present.
	TraceID string
	// MinDurationInput keeps the operator’s original Go duration expression for the search form.
	MinDurationInput string
	// SelectedWindow is the highlighted preset, or empty for exact dates.
	SelectedWindow string
	// RecentWindow carries a rolling preset through paging.
	RecentWindow string
	// Windows are the allowed rolling presets for this installation.
	Windows []timerange.Preset
	// Search carries the applied bounds, pagination and span filters.
	storage.Search
	// KeepExactBounds preserves the applied start and end on reload.
	KeepExactBounds bool
}

// ParseFilters reads the shared time controls and trace search inputs.
func ParseFilters(form url.Values, now time.Time, maxRange time.Duration) (Filters, error) {
	selection, exact, err := traceInterval(form, now, maxRange)
	if err != nil {
		return Filters{}, errors.Join(query.ErrInvalidQuery, err)
	}
	filters := submittedFilters(form, selection, exact, maxRange)
	if size := form.Get("page_size"); !strings.IsEmpty(size) {
		filters.PageSize, err = strconv.Atoi(size)
		if err != nil {
			return Filters{}, errors.Join(query.ErrInvalidQuery, err)
		}
	}
	return filters.withMinDuration(form.Get("min_duration"))
}

// RetryFilters restores valid trace controls even when another field was malformed at the deadline.
func RetryFilters(form url.Values, now time.Time, maxRange time.Duration) Filters {
	selection, exact, err := traceInterval(form, now, maxRange)
	if err != nil {
		selection = timerange.Default(now, maxRange)
	}
	filters := submittedFilters(form, selection, exact, maxRange)
	if size := form.Get("page_size"); !strings.IsEmpty(size) {
		filters.PageSize, err = strconv.Atoi(size)
		if err != nil {
			filters.PageSize = 0
		}
	}
	parsed, err := filters.withMinDuration(form.Get("min_duration"))
	if err != nil {
		return filters
	}
	return parsed
}

func traceInterval(form url.Values, now time.Time, maxRange time.Duration) (timerange.Selection, bool, error) {
	if strings.IsEmpty(form.Get("trace_id")) {
		return timerange.ResolveForm(form, form.Get("page_token"), now, maxRange)
	}
	selection, err := timerange.ResolveLookup(form, now, maxRange)
	return selection, true, err
}

func submittedFilters(form url.Values, selection timerange.Selection, exact bool, maxRange time.Duration) Filters {
	if exact {
		selection.SearchWindow = strings.Empty
	}
	windows, selected := selection.Presets(maxRange)
	bounds := storage.SearchBounds{StartTime: selection.StartTime, EndTime: selection.EndTime, PageToken: form.Get("page_token")}
	search := storage.Search{
		SearchBounds: bounds, Service: form.Get("service"), Instance: form.Get("instance"), Protocol: form.Get("protocol"),
		Operation: form.Get("operation"), Status: form.Get("status"), SpanSelection: storage.RootSpans,
	}
	return Filters{
		Search: search, logFilters: originatingLogs(form), TraceID: strings.ToLower(form.Get("trace_id")),
		Windows: windows, SelectedWindow: selected, RecentWindow: selection.SearchWindow, KeepExactBounds: exact,
	}
}

func (f Filters) withMinDuration(value string) (Filters, error) {
	if strings.IsEmpty(value) {
		return f, nil
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration < 0 {
		return Filters{}, query.ErrInvalidQuery
	}
	f.MinDurationInput, f.minDuration = value, duration.String()
	f.MinDurationNS = uint64(duration)
	return f, nil
}

// LogControls carries the originating Logs fields without corresponding Traces controls.
func (f Filters) LogControls() map[string]string {
	if strings.IsEmpty(f.TraceID) || f.logFilters == nil {
		return nil
	}
	values := map[string]string{"from": "logs"}
	for _, field := range []string{"severity", "text"} {
		if f.logFilters.Has(field) {
			values[field] = f.logFilters.Get(field)
		}
	}
	return values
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
func (f Filters) ReloadURL(maxRange time.Duration) string {
	if f.KeepExactBounds {
		return tracesURL(f.exactValues())
	}
	values := f.values()
	values.Set("window", timerange.Selection{SearchWindow: f.RecentWindow}.ReloadWindow(maxRange))
	return tracesURL(values)
}

// NextURL continues with the same exact interval and filters.
func (f Filters) NextURL(token string) string {
	if strings.IsEmpty(token) {
		return strings.Empty
	}
	values := f.exactValues()
	values.Set("page_token", token)
	if !strings.IsEmpty(f.RecentWindow) {
		values.Set("search_window", f.RecentWindow)
	}
	return tracesURL(values)
}

func (f Filters) selection() timerange.Selection {
	return timerange.Selection{
		StartTime: f.StartTime, EndTime: f.EndTime, SearchWindow: f.RecentWindow,
	}
}

func (f Filters) navigation() timerange.Navigation {
	return f.selection().Navigation(f.Service, f.Protocol, f.Instance)
}

// BucketURL searches one activity bucket with the applied signal filters.
func (f Filters) BucketURL(start, end time.Time) string {
	values := f.values()
	timerange.Selection{StartTime: start, EndTime: end}.SetBounds(values)
	return tracesURL(values)
}

// ActivityURL preserves the exact bounds and filters used by the chart.
func (f Filters) ActivityURL() string {
	return "/traces/activity?" + f.exactValues().Encode()
}

// TraceURL opens a trace in the exact search context displayed in the results.
func (f Filters) TraceURL(traceID string) string {
	values := f.exactValues()
	values.Set("trace_id", traceID)
	return tracesURL(values)
}

func (f Filters) backURL() string {
	f.TraceID = strings.Empty
	return tracesURL(f.exactValues())
}

func (f Filters) relatedLogsURL() string {
	values := url.Values{
		"start_time": {f.StartTime.Format(time.RFC3339Nano)},
		"end_time":   {f.EndTime.Format(time.RFC3339Nano)},
		"trace_id":   {f.TraceID},
	}
	maps.Copy(values, f.logFilters)
	if f.logFilters != nil && f.PageSize > 0 {
		values.Set("page_size", strconv.Itoa(f.PageSize))
	}
	for key, value := range map[string]string{"service": f.Service, "instance": f.Instance, "protocol": f.Protocol} {
		if !strings.IsEmpty(value) {
			values.Set(key, value)
		}
	}
	return "/logs?" + values.Encode()
}

func (f Filters) exactValues() url.Values {
	values := f.values()
	values.Set("start_time", f.StartTime.Format(time.RFC3339Nano))
	values.Set("end_time", f.EndTime.Format(time.RFC3339Nano))
	return values
}

func (f Filters) values() url.Values {
	values := url.Values{}
	if !strings.IsEmpty(f.TraceID) && f.logFilters != nil {
		maps.Copy(values, f.logFilters)
		values.Set("from", "logs")
	}
	optional := map[string]string{
		"service": f.Service, "instance": f.Instance, "protocol": f.Protocol, "operation": f.Operation, "trace_id": f.TraceID,
		"status": f.Status, "min_duration": f.minDuration,
	}
	for key, value := range optional {
		if !strings.IsEmpty(value) {
			values.Set(key, value)
		}
	}
	if f.PageSize > 0 {
		values.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return values
}

func tracesURL(values url.Values) string {
	return "/traces?" + values.Encode()
}
