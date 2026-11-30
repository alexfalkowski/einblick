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

Metric and trace receivers acknowledge receipt and discard payloads until their
persistence steps. The receivers keep payloads out of stdout. Outgoing metric
and trace exporters use the configured telemetry path.
