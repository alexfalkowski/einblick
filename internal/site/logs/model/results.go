package model

import (
	"encoding/hex"
	"unicode/utf8"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

const matchContextRunes = 12

var severityOptions = []FilterOption{
	{Value: "DEBUG", Label: "logs.level.debug"},
	{Value: "INFO", Label: "logs.level.info"},
	{Value: "WARN", Label: "logs.level.warn"},
	{Value: "ERROR", Label: "logs.level.error"},
	{Value: "FATAL", Label: "logs.level.fatal"},
}

// NewLogs builds the view model for a page of logs.
func NewLogs(ctx context.Context, search query.Search, results *storage.LogRecords, maxRange time.Duration) (*Logs, error) {
	viewModel := logControls(search, results, maxRange)
	viewModel.Rows = make([]LogRow, len(results.Logs))
	for i, stored := range results.Logs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		row, err := newLogRow(stored, viewModel.Filters.MessageText)
		if err != nil {
			return nil, err
		}

		row.TraceURL = search.TraceURL(row.TraceID)
		row.RelatedLogsURL = search.RelatedLogsURL(row.TraceID)
		viewModel.Rows[i] = row
	}
	return viewModel, nil
}

// NewTimeoutPage shows the search controls and retention cutoff after a query deadline.
func NewTimeoutPage(search query.Search, services []string, cutoff time.Time, maxRange time.Duration) *LogPage {
	logs := logControls(search, &storage.LogRecords{RetentionStart: cutoff}, maxRange)
	return &LogPage{Logs: logs, Services: services, TimedOut: true}
}

func logControls(search query.Search, results *storage.LogRecords, maxRange time.Duration) *Logs {
	filters := search.Query()
	windows, selectedWindow := search.Time.Presets(maxRange)
	return &Logs{
		Instances:      search.InstancePicker(results.InstanceIDs),
		Navigation:     search.Time.Navigation(filters.Service, filters.Protocol, filters.Instance),
		QueryURL:       search.ReloadURL(maxRange),
		ActivityURL:    search.ActivityURL(),
		NextURL:        search.NextURL(results.NextPageToken),
		RetentionStart: results.RetentionStart,
		Filters: Filters{
			KeepExactBounds: search.KeepExactBounds,
			StartTime:       filters.StartTime,
			EndTime:         filters.EndTime,
			ServiceName:     filters.Service,
			Instance:        filters.Instance,
			Protocol:        filters.Protocol,
			MessageText:     filters.Text,
			Severity:        filters.Severity,
			TraceID:         filters.TraceID,
			SeverityOptions: severityOptions,
			Windows:         windows,
			SelectedWindow:  selectedWindow,
			RecentWindow:    search.Time.SearchWindow,
			PageSize:        filters.PageSize,
		},
	}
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
