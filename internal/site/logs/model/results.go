package model

import (
	"encoding/hex"
	"unicode/utf8"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

const matchContextRunes = 12

// Results holds the rows, activity and continuation for a completed search.
type Results struct {
	// Activity contains the chart for a full page or an in-page search.
	Activity *activity.Activity
	// NextURL continues the current search. It is empty on the last page.
	NextURL string

	retentionStart time.Time

	// Rows contains matching logs in newest-first order.
	Rows []LogRow
}

// LogRow contains the table values and expandable details for a result.
type LogRow struct {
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
	Details LogDetails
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

// SetResults prepares log rows and adds them to the page with the query's activity.
func (l *LogPage) SetResults(ctx context.Context, records *storage.LogRecords, buckets *query.Activity) error {
	rows := make([]LogRow, len(records.Logs))
	for i, stored := range records.Logs {
		if err := ctx.Err(); err != nil {
			return err
		}

		row, err := newLogRow(stored, l.Filters.MessageText)
		if err != nil {
			return err
		}

		row.TraceURL = l.search.TraceURL(row.TraceID)
		row.RelatedLogsURL = l.search.RelatedLogsURL(row.TraceID)
		rows[i] = row
	}
	l.Results = Results{
		Rows: rows, Activity: activity.New(buckets, l.search.BucketURL), NextURL: l.search.NextURL(records.NextPageToken),
		retentionStart: records.RetentionStart,
	}
	l.setLinks(records.InstanceIDs)
	return nil
}

func newLogRow(stored *storage.Log, search string) (LogRow, error) {
	var entry logs.LogRecord
	var source logs.ResourceLogs
	var scope logs.ScopeLogs
	decoder := proto.NewJSON()

	if err := decoder.Decode(bytes.NewReader(stored.Record), &entry); err != nil {
		return LogRow{}, err
	}

	if err := decoder.Decode(bytes.NewReader(stored.Resource), &source); err != nil {
		return LogRow{}, err
	}

	if err := decoder.Decode(bytes.NewReader(stored.Scope), &scope); err != nil {
		return LogRow{}, err
	}

	var severity string
	if level := entry.GetSeverityNumber(); level != logs.SeverityNumber_SEVERITY_NUMBER_UNSPECIFIED {
		severity = strings.TrimPrefix(level.String(), "SEVERITY_NUMBER_")
	} else {
		severity = strings.Empty
	}

	message, messageLabel := logMessage(entry.GetBody())

	return LogRow{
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
