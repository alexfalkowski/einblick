package model

import (
	"encoding/hex"
	"math"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/fields"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

const (
	hoursPerDay              = 24
	requestDurationPrecision = 2
)

// LogDetails holds the supplemental values displayed for a log entry.
type LogDetails struct {
	// Timing describes the timestamps and receipt offset shown in the inspector.
	Timing LogTiming

	// Request summarizes the HTTP or gRPC request reported by the log.
	Request RequestDetails

	// Body contains the original value, including structured and blank messages.
	Body fields.Value

	// Environment is the deployment environment when supplied by the resource.
	Environment string

	// SpanID is the hexadecimal span identifier, when present.
	SpanID string

	// EventName is the producer's optional event name.
	EventName string

	// Attributes contains the record's attributes in their original order.
	Attributes []fields.Field

	// Resource describes the source, including resource attributes and metadata.
	Resource []fields.Field

	// Scope describes the instrumentation scope and its attributes.
	Scope []fields.Field

	// DroppedAttributes is the number of attributes the producer dropped.
	DroppedAttributes uint32

	// Flags contains the original OTLP log flags.
	Flags uint32
}

// LogTiming explains the selected event time and when the service received the log.
type LogTiming struct {
	// ObservedAt is the producer's observation time, or zero when absent.
	ObservedAt time.Time

	// ReceivedAt is the receipt timestamp in UTC, with its original precision.
	ReceivedAt time.Time

	// EventTimeLabel identifies the timestamp used as the event time.
	EventTimeLabel string

	// ReceiptOffset is the formatted absolute difference between event and receipt.
	ReceiptOffset string

	// ReceiptLabel identifies the label for an earlier, later or simultaneous receipt.
	ReceiptLabel string
}

// RequestDetails presents the status and duration reported by an HTTP or gRPC log.
type RequestDetails struct {
	// Status is the HTTP or gRPC status when identifiable from the attributes.
	Status string

	// StatusLabel identifies the protocol-specific status label.
	StatusLabel string

	// Duration is a formatted duration from a request log, when available.
	Duration string
}

func logDetails(stored *storage.Log, entry *logs.LogRecord, source *logs.ResourceLogs, scope *logs.ScopeLogs) LogDetails {
	return LogDetails{
		Body:              fields.FromValue(entry.GetBody()),
		Attributes:        fields.FromAttributes(entry.GetAttributes()),
		Resource:          fields.FromResource(source.GetResource(), source.GetSchemaUrl()),
		Scope:             fields.FromScope(scope.GetScope(), scope.GetSchemaUrl()),
		Environment:       stringAttribute(source.GetResource().GetAttributes(), "deployment.environment.name"),
		Request:           requestDetails(entry.GetAttributes()),
		Timing:            logTiming(stored.EventTime, stored.ReceiveTime, entry),
		SpanID:            hex.EncodeToString(entry.GetSpanId()),
		EventName:         entry.GetEventName(),
		DroppedAttributes: entry.GetDroppedAttributesCount(),
		Flags:             entry.GetFlags(),
	}
}

func logTiming(event, received time.Time, entry *logs.LogRecord) LogTiming {
	timing := LogTiming{ReceivedAt: received.UTC()}
	if observed := entry.GetObservedTimeUnixNano(); observed != 0 {
		// Split the unsigned value before converting to preserve times after 2262.
		//nolint:gosec // Each quotient and remainder fits in int64.
		timing.ObservedAt = time.Unix(int64(observed / uint64(time.Second))).Add(time.Duration(observed % uint64(time.Second)).Duration()).UTC()
	}

	switch {
	case entry.GetTimeUnixNano() != 0:
		timing.EventTimeLabel = "logs.timestamp"
	case !timing.ObservedAt.IsZero():
		timing.EventTimeLabel = "logs.observed"
	default:
		timing.EventTimeLabel = "logs.received"
		return timing
	}

	timing.ReceiptOffset, timing.ReceiptLabel = receiptOffset(event, timing.ReceivedAt)
	return timing
}

func receiptOffset(event, received time.Time) (string, string) {
	if event.Equal(received) {
		return strings.Empty, "logs.received_same"
	}

	// A time.Duration saturates for part of the supported OTLP timestamp range.
	seconds := float64(received.Unix()-event.Unix()) + float64(received.Nanosecond()-event.Nanosecond())/float64(time.Second)

	var label string
	if received.Before(event) {
		label = "logs.received_earlier"
	} else {
		label = "logs.received_later"
	}

	return durationText(math.Abs(seconds), 0), label
}

func requestDetails(attributes []*common.KeyValue) RequestDetails {
	var details RequestDetails
	switch stringAttribute(attributes, "system") {
	case "http":
		details.StatusLabel = "logs.http_status"
		for _, attribute := range attributes {
			if code, ok := attribute.GetValue().GetValue().(*common.AnyValue_IntValue); attribute.GetKey() == "code" && ok {
				details.Status = strconv.FormatInt(code.IntValue, 10)
				break
			}
		}
	case "grpc":
		details.StatusLabel = "logs.grpc_status"
		details.Status = stringAttribute(attributes, "code")
	default:
		return details
	}

	if elapsed, err := time.ParseDuration(stringAttribute(attributes, "duration")); err == nil && elapsed >= 0 {
		details.Duration = durationText(elapsed.Duration().Seconds(), requestDurationPrecision)
	}
	return details
}

func durationText(seconds float64, precision int) string {
	minute, hour := time.Minute.Duration().Seconds(), time.Hour.Duration().Seconds()
	day := hoursPerDay * hour

	var (
		value float64
		unit  string
	)
	switch {
	case seconds >= day:
		value, unit = seconds/day, "d"
	case seconds >= hour:
		value, unit = seconds/hour, "h"
	case seconds >= minute:
		value, unit = seconds/minute, "min"
	case seconds < 1:
		value, unit = seconds/time.Millisecond.Duration().Seconds(), "ms"
	default:
		value, unit = seconds, "s"
	}

	if value > 0 && value < 1 && unit == "ms" {
		return "<1 ms"
	}
	return strings.Concat(strconv.FormatFloat(value, 'f', precision, 64), " ", unit)
}
