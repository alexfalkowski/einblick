package storage

import (
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

const traceIDHexLength = 32

// IsTraceIDValid reports whether id can be used as an exact trace filter.
func IsTraceIDValid(id string) bool {
	if len(id) != traceIDHexLength {
		return false
	}

	_, err := hex.DecodeString(id)
	return err == nil
}

// Query selects log records that match all filters. Continuations use the same
// filters. Text filters accept literal substrings only.
type Query struct {
	// StartTime is the inclusive absolute time, encoded as RFC 3339 with nanosecond precision.
	StartTime time.Time `json:"start_time"`

	// EndTime is the exclusive absolute time. Query bounds must fit the stored OTLP time range.
	EndTime time.Time `json:"end_time"`

	// Service exactly matches the string resource attribute service.name; empty selects all.
	Service string `json:"service"`

	// Instance exactly matches the string resource attribute service.instance.id when supplied.
	Instance string `json:"instance,omitempty"`

	// Protocol selects request logs by their reported HTTP or gRPC system.
	Protocol string `json:"protocol,omitempty"`

	// Severity is an exact OTLP severity suffix, such as INFO or ERROR; empty selects all.
	Severity string `json:"severity"`

	// Text is a case-sensitive literal substring of string bodies only; empty selects all.
	Text string `json:"text"`

	// TraceID is a 32-character hexadecimal trace ID; empty selects all.
	TraceID string `json:"trace_id"`

	// PageToken continues a previous query with identical filters and page size.
	PageToken string `json:"page_token"`

	// PageSize requests at most Config.MaxResults records; zero uses that maximum.
	PageSize int `json:"page_size"`
	// IncludeInstanceIDs requests the service-wide reporting IDs for the selected interval.
	IncludeInstanceIDs bool `json:"-"`
}

// Prepare normalizes the time bounds to UTC, applies the default page size,
// and validates the range and filters before admission.
func (q *Query) Prepare(cfg *query.Config) error {
	q.StartTime, q.EndTime = q.StartTime.UTC(), q.EndTime.UTC()
	if q.PageSize == 0 {
		q.PageSize = cfg.MaxResults
	}

	if err := cfg.ValidateRange(q.StartTime, q.EndTime); err != nil {
		return err
	}
	if q.PageSize < 1 || q.PageSize > cfg.MaxResults || !query.IsProtocolValid(q.Protocol) {
		return query.ErrInvalidQuery
	}
	if !strings.IsEmpty(q.Severity) {
		if _, ok := logs.SeverityNumber_value[strings.Concat("SEVERITY_NUMBER_", q.Severity)]; !ok {
			return query.ErrInvalidQuery
		}
	}
	if !strings.IsEmpty(q.TraceID) && !IsTraceIDValid(q.TraceID) {
		return query.ErrInvalidQuery
	}
	return nil
}

// LogRecords contains complete records in descending event-time/ID order.
// An empty Logs slice means no records matched the query.
type LogRecords struct {
	// InstanceIDs lists the requested reporting IDs, most recent first.
	InstanceIDs []string
	// RetentionStart is the inclusive local event-time cutoff used for the read.
	RetentionStart time.Time

	// NextPageToken is empty at exhaustion. It is opaque, query-bound and stateless.
	NextPageToken string

	// Logs contains records with their original typed protobuf JSON context.
	Logs []*Log
}

// Log retains a stored record and its shared headers without flattening typed values.
type Log struct {
	// EventTime is the selected Timestamp, ObservedTimestamp or receipt time.
	EventTime time.Time

	// ReceiveTime is server receipt time, separate from original record times.
	ReceiveTime time.Time

	// Resource is the complete protobuf JSON ResourceLogs header without scopes.
	Resource json.RawMessage

	// Scope is the complete protobuf JSON ScopeLogs header without records.
	Scope json.RawMessage

	// Record is the original complete protobuf JSON LogRecord.
	Record json.RawMessage

	// ID is the record's local identity within its database.
	ID int64
}
