package model

import (
	"maps"
	"path"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// Filters binds the browser form to the repository operations and the shared time controls.
type Filters struct {
	// logFilters restores the originating Logs search when following a correlation link.
	logFilters url.Values
	// minDuration is the parsed duration formatted for generated URLs.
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
	var bounds storage.SearchBounds
	bounds.PageToken = form.Get("page_token")
	traceID := strings.ToLower(form.Get("trace_id"))

	var selection timerange.Selection
	var keepExactBounds bool
	var err error
	if strings.IsEmpty(traceID) {
		selection, keepExactBounds, err = timerange.ResolveForm(form, bounds.PageToken, now, maxRange)
	} else {
		selection, err = timerange.ResolveLookup(form, now, maxRange)
		keepExactBounds = true
	}
	if err != nil {
		return Filters{}, errors.Join(query.ErrInvalidQuery, err)
	}

	bounds.StartTime, bounds.EndTime = selection.StartTime, selection.EndTime

	if value := form.Get("page_size"); !strings.IsEmpty(value) {
		bounds.PageSize, err = strconv.Atoi(value)
		if err != nil {
			return Filters{}, errors.Join(query.ErrInvalidQuery, err)
		}
	}

	minDurationInput := form.Get("min_duration")
	var duration time.Duration
	var minDuration string
	if !strings.IsEmpty(minDurationInput) {
		duration, err = time.ParseDuration(minDurationInput)
		if err != nil || duration < 0 {
			return Filters{}, query.ErrInvalidQuery
		}
		minDuration = duration.String()
	}

	windows, selected := selection.Presets(maxRange)
	search := storage.Search{
		SearchBounds: bounds, Service: form.Get("service"), Instance: form.Get("instance"), Protocol: form.Get("protocol"),
		Operation:     form.Get("operation"),
		MinDurationNS: uint64(duration), Status: form.Get("status"),
		SpanSelection: storage.RootSpans,
	}
	filters := Filters{
		Search: search, logFilters: originatingLogs(form),
		MinDurationInput: minDurationInput, minDuration: minDuration,
		TraceID: traceID, Windows: windows,
		SelectedWindow: selected, RecentWindow: selection.SearchWindow, KeepExactBounds: keepExactBounds,
	}
	return filters, nil
}

func originatingLogs(form url.Values) url.Values {
	if form.Get("from") != "logs" {
		return nil
	}
	values := url.Values{}
	for _, key := range []string{"service", "severity", "text", "page_size"} {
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

func (f Filters) navigation() timerange.Navigation {
	selection := timerange.Selection{
		StartTime: f.StartTime, EndTime: f.EndTime, SearchWindow: f.RecentWindow,
	}
	return selection.Navigation(f.Service, f.Protocol, f.Instance)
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

// Results contains one search page or a retained trace.
type Results struct {
	// OpenTrace is the lookup opened over the search results by a full-page trace link.
	OpenTrace *Results

	// Activity counts one matching root span per trace over the search range.
	Activity *activity.Activity
	// Services contains the names available in the service filter.
	Services []string

	// TimelineTicks labels the start, midpoint and end in a shared time unit.
	TimelineTicks [3]string

	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation

	// RetentionStart is the earliest retained start at query time.
	RetentionStart time.Time
	// SearchErrorLabel identifies the localized message when a saved trace opens over an unavailable search.
	SearchErrorLabel string
	// QueryURL is the first-page reload URL.
	QueryURL string
	// NextURL is empty at exhaustion.
	NextURL string
	// BackURL returns from lookup to the originating trace search.
	BackURL string
	// RelatedLogsURL searches logs for the same trace within the same dates.
	RelatedLogsURL string
	// Traces contains the latest matching root span per trace in search order.
	Traces []TraceRow
	// Resources holds the shared source details referenced by waterfall rows.
	Resources []*TraceResource
	// Scopes holds the instrumentation fields referenced by waterfall rows.
	Scopes []*TraceScope
	// Spans contains all retained spans in chronological order.
	Spans []SpanRow
	// Filters are the applied filter values and time controls.
	Filters Filters
}

// TraceRow adds a browser detail link to the matching span summary.
type TraceRow struct {
	// URL opens the retained trace over the current search.
	URL string
	// Summary describes the latest matching root span.
	storage.Summary
}

// ScopeLabel shows the package name for a path-like instrumentation scope.
func (r TraceRow) ScopeLabel() string {
	if strings.IsEmpty(r.Scope) {
		return strings.Empty
	}
	return path.Base(r.Scope)
}

// Duration formats the matching span's duration for the results table.
func (r TraceRow) Duration() string {
	return formatSpanDuration(r.DurationNS)
}

// StatusLabel returns the catalog key for the matching span status.
func (r TraceRow) StatusLabel() string {
	return statusLabel(r.Status)
}

func formatSpanDuration(ns uint64) string {
	unit, suffix := spanDurationUnit(ns)
	if unit == time.Nanosecond {
		return strconv.FormatUint(ns, 10) + " " + suffix
	}
	return strconv.FormatFloat(float64(ns)/float64(unit), 'f', 2, 64) + " " + suffix
}

func spanDurationUnit(ns uint64) (time.Duration, string) {
	switch {
	case ns < uint64(time.Microsecond):
		return time.Nanosecond, "ns"
	case ns < uint64(time.Millisecond):
		return time.Microsecond, "µs"
	case ns < uint64(time.Second):
		return time.Millisecond, "ms"
	default:
		return time.Second, "s"
	}
}

func statusLabel(status trace.Status_StatusCode) string {
	switch status {
	case trace.Status_STATUS_CODE_ERROR:
		return "traces.status_error"
	case trace.Status_STATUS_CODE_OK:
		return "traces.status_ok"
	case trace.Status_STATUS_CODE_UNSET:
		return "traces.status_unset"
	default:
		return "traces.status_unknown"
	}
}

// NewSearchResults builds the trace links and navigation for a search page.
func NewSearchResults(filters Filters, summaries *storage.TraceSummaries, maxRange time.Duration) *Results {
	results := &Results{
		Navigation: filters.navigation(),
		Filters:    filters, QueryURL: filters.ReloadURL(maxRange),
		NextURL: filters.NextURL(summaries.NextPageToken), RetentionStart: summaries.RetentionStart,
	}
	results.Traces = make([]TraceRow, len(summaries.Rows))
	for i, row := range summaries.Rows {
		results.Traces[i] = TraceRow{Summary: row, URL: filters.TraceURL(row.TraceID)}
	}
	return results
}
