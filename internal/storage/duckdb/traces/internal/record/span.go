// Package record maps the DuckDB span columns to the pinned OTLP schema.
package record

import (
	"encoding/base64"

	"github.com/alexfalkowski/go-service/v3/strings"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Encode returns the unprojected fields for DuckDB's text list parameter.
// An empty Status still records presence, even when the code is unset.
func Encode(span *trace.Span) (string, error) {
	rest := proto.CloneOf(span)
	rest.TraceId, rest.SpanId, rest.ParentSpanId = nil, nil, nil
	rest.Name, rest.Kind = strings.Empty, 0
	rest.StartTimeUnixNano, rest.EndTimeUnixNano = 0, 0
	if status := rest.GetStatus(); status != nil {
		status.Code = 0
	}

	content, err := proto.Marshal(rest)
	if err != nil {
		return strings.Empty, err
	}
	return base64.StdEncoding.EncodeToString(content), nil
}

// Span holds the native columns and binary payload shared by lookup and replay.
type Span struct {
	name                      string
	traceID, spanID, parentID []byte
	content                   []byte
	start, end                uint64
	kind                      trace.Span_SpanKind
	status                    trace.Status_StatusCode
}

// Columns supplies scan destinations in the order used by both span queries.
func (s *Span) Columns() []any {
	return []any{&s.traceID, &s.spanID, &s.parentID, &s.name, &s.kind, &s.status, &s.start, &s.end, &s.content}
}

// Decode restores the supported OTLP fields without introducing an absent status.
func (s *Span) Decode() (*trace.Span, error) {
	span := &trace.Span{}
	options := proto.UnmarshalOptions{DiscardUnknown: true}
	if err := options.Unmarshal(s.content, span); err != nil {
		return nil, err
	}
	span.TraceId, span.SpanId, span.ParentSpanId = s.traceID, s.spanID, s.parentID
	span.Name, span.Kind = s.name, s.kind
	span.StartTimeUnixNano, span.EndTimeUnixNano = s.start, s.end
	if status := span.GetStatus(); status != nil {
		status.Code = s.status
	}
	return span, nil
}
