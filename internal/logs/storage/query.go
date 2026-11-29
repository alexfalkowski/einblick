package storage

import (
	"encoding/hex"

	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/time"
)

const traceIDHexLength = 32

// ValidTraceID reports whether id can be used as an exact trace filter.
func ValidTraceID(id string) bool {
	if len(id) != traceIDHexLength {
		return false
	}

	_, err := hex.DecodeString(id)
	return err == nil
}

// Query selects one log page. Filters are conjunctive and remain fixed
// across pages; SQL text and arbitrary expressions are never accepted.
type Query struct {
	// StartTime is the inclusive absolute time, encoded as RFC 3339 with nanosecond precision.
	StartTime time.Time `json:"start_time"`

	// EndTime is the exclusive absolute time. Query bounds must fit the stored OTLP time range.
	EndTime time.Time `json:"end_time"`

	// Service exactly matches the string resource attribute service.name; empty selects all.
	Service string `json:"service"`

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
}

// Page contains complete records in descending event-time/ID order. Errors
// return no page; an empty Logs slice means no matches in the searched range.
type Page struct {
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
