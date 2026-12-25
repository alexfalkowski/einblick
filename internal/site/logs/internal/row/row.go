package row

import (
	"encoding/hex"
	"unicode/utf8"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/internal/filter"
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/proto"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

const (
	matchContextRunes = 12
)

// Log contains the table values and expandable details for a matching record.
type Log struct {
	// EventTime is the event timestamp in UTC, with its original precision.
	EventTime time.Time

	// ServiceName identifies the service that produced the log, when known.
	ServiceName string

	// Severity is the normalized level used for the table label and color.
	Severity string

	// ReportedSeverity preserves the level label supplied by the producing service.
	ReportedSeverity string

	// Message preserves the text of a nonblank string message.
	Message string

	// MessageLabel identifies the localized summary for an empty or structured message.
	MessageLabel string

	// TraceID is the hexadecimal trace identifier, when present.
	TraceID string

	// TraceURL opens the distributed trace in the applied range when a valid ID is present.
	TraceURL string

	// RelatedLogsURL opens the current search with the row's trace as a filter.
	RelatedLogsURL string

	// Match holds a preview of the first literal message match, when present.
	Match *MessageMatch

	// Details contains the fields shown when the row is expanded.
	Details Details
}

// MessageMatch provides the parts of a message preview around the search text.
type MessageMatch struct {
	// Before is the visible context before the match.
	Before string

	// Text is the matching text as it appears in the original message.
	Text string

	// After is the visible context after the match.
	After string
}

// Build prepares rows in storage order and links them to the applied search.
func Build(ctx context.Context, records []*storage.Log, search filter.Search) ([]Log, error) {
	rows := make([]Log, len(records))
	text := search.Query().Text
	for i, stored := range records {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		row, err := newLog(stored, text)
		if err != nil {
			return nil, err
		}

		row.TraceURL = search.TraceURL(row.TraceID)
		row.RelatedLogsURL = search.RelatedLogsURL(row.TraceID)
		rows[i] = row
	}
	return rows, nil
}

func newLog(stored *storage.Log, search string) (Log, error) {
	var (
		entry  logs.LogRecord
		source logs.ResourceLogs
		scope  logs.ScopeLogs
	)
	decoder := proto.NewJSON()

	if err := decoder.Decode(bytes.NewReader(stored.Record), &entry); err != nil {
		return Log{}, err
	}

	if err := decoder.Decode(bytes.NewReader(stored.Resource), &source); err != nil {
		return Log{}, err
	}

	if err := decoder.Decode(bytes.NewReader(stored.Scope), &scope); err != nil {
		return Log{}, err
	}

	var severity string
	if level := entry.GetSeverityNumber(); level != logs.SeverityNumber_SEVERITY_NUMBER_UNSPECIFIED {
		severity = strings.TrimPrefix(level.String(), "SEVERITY_NUMBER_")
	} else {
		severity = strings.Empty
	}

	message, messageLabel := logMessage(entry.GetBody())

	return Log{
		EventTime:        stored.EventTime.UTC(),
		ServiceName:      stringAttribute(source.GetResource().GetAttributes(), "service.name"),
		Severity:         severity,
		ReportedSeverity: entry.GetSeverityText(),
		Message:          message,
		MessageLabel:     messageLabel,
		Match:            messageMatch(message, search),
		TraceID:          hex.EncodeToString(entry.GetTraceId()),
		Details:          logDetails(stored, &entry, &source, &scope),
	}, nil
}

func messageMatch(message, search string) *MessageMatch {
	if strings.IsEmpty(search) {
		return nil
	}
	before, after, found := strings.Cut(message, search)
	if !found {
		return nil
	}

	start, end := len(before), 0
	for range matchContextRunes {
		_, left := utf8.DecodeLastRuneInString(before[:start])
		_, right := utf8.DecodeRuneInString(after[end:])
		start -= left
		end += right
	}

	var prefix, suffix string
	if start > 0 {
		prefix = "…" + before[start:]
	} else {
		prefix = before[start:]
	}
	if end < len(after) {
		suffix = after[:end] + "…"
	} else {
		suffix = after[:end]
	}
	return &MessageMatch{Before: prefix, Text: search, After: suffix}
}

// logMessage returns the displayed text or a catalog key for its fallback.
func logMessage(body *common.AnyValue) (string, string) {
	if body == nil {
		return strings.Empty, "logs.no_body"
	}

	text, ok := body.GetValue().(*common.AnyValue_StringValue)
	if !ok {
		return strings.Empty, "logs.structured_body"
	}
	if strings.IsEmpty(strings.TrimSpace(text.StringValue)) {
		return strings.Empty, "logs.no_body"
	}
	return text.StringValue, strings.Empty
}

func stringAttribute(attributes []*common.KeyValue, key string) string {
	for _, attribute := range attributes {
		if attribute.GetKey() != key {
			continue
		}

		if value, ok := attribute.GetValue().GetValue().(*common.AnyValue_StringValue); ok {
			return value.StringValue
		}
	}
	return strings.Empty
}
