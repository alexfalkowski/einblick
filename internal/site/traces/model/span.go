package model

import (
	"cmp"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/site/fields"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// SpanDetails presents a retained OTLP span and its source in the trace inspector.
type SpanDetails struct {
	// Record contains the original span, including its status and events.
	Record *trace.Span
	// Resource supplies the resource details shared by spans from this source.
	Resource *TraceResource
	// Scope supplies the shared instrumentation details.
	Scope *TraceScope
	// ID is the hexadecimal span ID used in links and parent references.
	ID string
	// Parent describes the span's relationship to its parent at lookup time.
	Parent SpanParent
	// Attributes presents the span's attributes with the same typed values as Logs.
	Attributes []fields.Field
}

// SpanParent describes a parent reference in the retained trace.
type SpanParent struct {
	// ID is the hexadecimal parent span ID, or empty for a root span.
	ID string
	// State distinguishes a root, a retained parent and a missing parent.
	State storage.ParentState
}

// IsMissing reports whether the referenced parent was absent at lookup time.
func (p SpanParent) IsMissing() bool {
	return p.State == storage.ParentMissing
}

// Start returns the recorded start time in UTC.
func (s SpanDetails) Start() time.Time {
	return query.Timestamp(s.Record.GetStartTimeUnixNano())
}

// End returns the recorded end time in UTC.
func (s SpanDetails) End() time.Time {
	return query.Timestamp(s.Record.GetEndTimeUnixNano())
}

// DurationNS returns the exact elapsed nanoseconds across the OTLP timestamp range.
func (s SpanDetails) DurationNS() uint64 {
	return s.Record.GetEndTimeUnixNano() - s.Record.GetStartTimeUnixNano()
}

// Duration formats the elapsed time for display.
func (s SpanDetails) Duration() string {
	return formatSpanDuration(s.DurationNS())
}

// Status returns the span's OTLP status code.
func (s SpanDetails) Status() trace.Status_StatusCode {
	return s.Record.GetStatus().GetCode()
}

// StatusLabel returns the catalog key for the span's status.
func (s SpanDetails) StatusLabel() string {
	return statusLabel(s.Status())
}

// Kind returns the OTLP role for display when the producer specified one.
func (s SpanDetails) Kind() string {
	kind := s.Record.GetKind()
	if kind == trace.Span_SPAN_KIND_UNSPECIFIED {
		return strings.Empty
	}
	return strings.TrimPrefix(kind.String(), "SPAN_KIND_")
}

// Context returns the recorded HTTP route or RPC method when it adds to the span name.
func (s SpanDetails) Context() string {
	attributes := s.Record.GetAttributes()
	method := cmp.Or(spanAttribute(attributes, "http.request.method"), spanAttribute(attributes, "http.method"))
	route := spanAttribute(attributes, "http.route")
	rpc := spanAttribute(attributes, "rpc.method")
	text := cmp.Or(strings.TrimSpace(method+" "+route), rpc)
	if text == s.Record.GetName() {
		return strings.Empty
	}
	return text
}

func spanAttribute(attributes []*common.KeyValue, name string) string {
	for _, attribute := range attributes {
		if attribute.GetKey() == name {
			return attribute.GetValue().GetStringValue()
		}
	}
	return strings.Empty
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
