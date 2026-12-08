package storage

import (
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// ParentState describes the parent relationship in the retained trace at lookup time.
type ParentState string

// ParentRoot identifies a span with no parent ID.
const ParentRoot ParentState = "root"

// ParentPresent identifies a span whose parent is retained.
const ParentPresent ParentState = "present"

// ParentMissing identifies a span whose referenced parent is absent.
const ParentMissing ParentState = "missing"

// Span holds a retained record and its shared, read-only OTLP headers.
type Span struct {
	// Record is the original span, including its attributes, events and links.
	Record *trace.Span
	// Resource is shared by spans with identical resource metadata and schema URL.
	Resource *trace.ResourceSpans
	// Scope is shared by spans with identical scope metadata and schema URL.
	Scope *trace.ScopeSpans
	// ParentState distinguishes roots, retained parents and missing parents.
	ParentState ParentState
}

// Trace contains the spans retained for a single trace ID at lookup time.
type Trace struct {
	// RetentionStart is the inclusive cutoff used for the lookup.
	RetentionStart time.Time
	// Spans contains all retained spans in ascending start-time order.
	Spans []Span
}
