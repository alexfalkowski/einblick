# Accepted design for telemetry

Einblick code uses [its internal logger package](../../../internal/telemetry/logger).
It preserves the go-service message and attribute API and owns the dependency
on go-service's logger. Use `slog.NewMultiHandler` to write application events
to stdout and send a best-effort copy to the destination in `telemetry.logger`
when that configuration selects OTLP. A configured stdout format needs one
handler. Omitting `telemetry.logger` disables the application logger. Use the
existing kind, protocol and endpoint settings. Production can target its own
gRPC listener on `localhost:9090`.

Use go-service's diagnostic logger as the stdout output in OTLP mode. Give the
shared framework logger that stdout output. The repository decorator uses one
logger for writes, reads and expiration. Ingestion and queries use `Diagnose`
to keep request metadata in pod logs, prevent recursive exports and keep query
traffic from generating retained logs. Backup, restore and expiration use
`Report` for outcomes suitable for retention.
Preserve go-service's independent stdout error handler for exporter failures.
Direct callers and the server use `logger.NewLogger`.
Go-service registers cleanup for the exporter on Einblick's lifecycle. The
stdout copy remains available when startup, storage or listener shutdown
prevents OTLP delivery.

The metric receiver acknowledges receipt and discards payloads until metric
persistence is implemented. Incoming telemetry payloads stay out of stdout.
Outgoing metric and trace exporters use the configured telemetry path.

OTLP receivers share [gRPC export failure mapping](../../../internal/transport/grpc)
for cancellation, deadlines and retryable local writes. Each receiver owns
validation and partial-success responses for its signal.

## Trace ingestion

Use span start as event time and keep exact start, end and receipt nanoseconds.
Accept valid late and future spans without an additional cutoff. Reject missing
timestamps and an end before the start. Preserve the pinned OTLP span, events,
links and resource and scope context. A span can arrive before its parent.

Trace tables expose the service and instance, scope name, span and parent IDs,
operation, kind and status in columns for filtering and assembly. Duration is
derived from the stored start and end nanoseconds. Protobuf JSON retains the
complete span, resource and scope for display and other attribute filters.

Identify a span by trace ID and span ID. An identical replay succeeds while
the span is retained, including after restore. Changed content for the same
identity is rejected, and the original stays in place. Commit accepted spans
before sending partial success for a mixed export. An expired identity can be
accepted again.
