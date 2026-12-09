# 📥 Telemetry ingestion

[← Back to README](../README.md)

## 📡 Export telemetry

The receivers implement these standard OTLP/gRPC methods using upstream
OpenTelemetry definitions, including gzip:

| Signal | RPC |
| --- | --- |
| Logs | `opentelemetry.proto.collector.logs.v1.LogsService/Export` |
| Metrics | `opentelemetry.proto.collector.metrics.v1.MetricsService/Export` |
| Traces | `opentelemetry.proto.collector.trace.v1.TraceService/Export` |

The [development configuration](configuration.md) exposes all three on gRPC
port `12000`.

## ✅ What success means

Einblick commits accepted logs, points and spans to DuckDB in one transaction
per export before acknowledging them. Empty exports succeed without a write.
R2 publication runs independently. To check a write, use the gRPC response’s
request ID to find `component=logs`, `component=metrics` or `component=traces`
diagnostics on stdout. Diagnostic logs omit the incoming payload.
Failed metric and trace exports report the DuckDB error category and known
filesystem causes such as permission denied or a full disk. For traced exports,
the DuckDB span carries the driver message.
[Read committed telemetry](queries.md) · [Backup and restore](operations.md)

## 📝 Log support and delivery

The supported log contract is the decoded OTLP log schema pinned in [go.mod](../go.mod).
Storage preserves all its known log, resource and scope fields: typed bodies
and attributes, 64-bit integers, bytes, nested arrays/key-value lists, severity,
correlation IDs/flags, event names, dropped counts and schema URLs. Optional
resource/scope/body messages remain optional. Empty containers containing no
records do not create stored logs. Wire fields unknown to the pinned protobuf
are outside this support boundary.

The database stores typed Protobuf JSON, whose type tags and decimal-string
64-bit integers preserve the original values. Nanoseconds also have exact
`UBIGINT` columns. For event time, prefer a nonzero `Timestamp`, then a nonzero
`ObservedTimestamp`, then server receipt time. Both original timestamps remain
unchanged, and receipt time is stored separately. [OTel log data model](https://opentelemetry.io/docs/specs/otel/logs/data-model/)

Late and future timestamps are accepted without cutoffs, including the full
OTLP unsigned range. Committed events outside local retention remain eligible
for backup until expiration. [Local retention](operations.md#-duckdb-snapshot-publication)

Repeated log exports create new records, including retries after a lost
response or ambiguous commit. Use `info` or `debug` logging to see log receipts
on stdout. [Recovery and compatibility](operations.md#-local-storage-and-recovery)

## 🔗 Trace support and delivery

Einblick stores completed spans independently, including spans whose parents
have yet to arrive. Root spans use an empty parent ID. A nonempty parent ID
must be eight bytes. The pinned OTLP schema preserves trace and span IDs, status,
events, links, typed attributes, and resource and instrumentation scope context.
The payload is stored as queryable Protobuf JSON. Unknown wire fields are
outside the supported schema. Start and end timestamps retain exact unsigned
nanoseconds, with server receipt time stored separately. The local retention
window uses span start time. Valid past and future spans can commit.

An identical replay of a retained trace ID and span ID succeeds and keeps the
original row and receipt time. Changed span or context content for the same
identity is rejected. A replay can be stored again after the original expires.
Rejection messages identify which problems occurred in the export, including
invalid IDs, invalid timestamps and conflicts with a retained span.
Use `component=traces` diagnostics for stored, replayed and rejected counts.

## 📊 Metric support and delivery

Einblick stores numeric gauges and sums and explicit histograms. Sums and
histograms support cumulative and delta temporality. Typed Protobuf JSON
preserves integer and floating-point values, flags, attributes, histogram
bounds and bucket counts, optional histogram sum, minimum and maximum, and
exemplars with their correlation IDs. The stored resource, scope and metric
headers preserve the pinned OTLP context. OTLP allows a histogram to omit both
bucket counts and bounds. For a recorded histogram with zero observations,
the sum must be zero or absent. Einblick rejects points in exponential histograms
and summaries. Point-free containers do not create rows.

The collection timestamp must be nonzero and determines event-time retention.
Einblick accepts past and future points. It keeps the original start and server
receipt times separately. An absent sum or histogram start is allowed and a
supplied start must be at or before collection. A point flagged as having no
recorded value preserves that marker. [OpenTelemetry metrics data model](https://opentelemetry.io/docs/specs/otel/metrics/data-model/)

A metric stream includes the resource and scope schema URLs, resource attributes,
scope name, version and attributes, the metric name, unit, kind, temporality and monotonicity, and
typed point attributes. Attribute order does not change the stream. Gauge
points are identified by collection time. Sums and histograms use their start
and collection times. A retained point replay keeps the original row and
headers, including after restart or restore. A changed point with the same
identity is rejected. After expiration, a replay can be stored again. Distinct
intervals, including overlaps, are preserved. Use `component=metrics`
diagnostics to see stored, replayed and rejected point counts.

## 📨 Responses

| Request | Response |
| --- | --- |
| Valid export or identical span or metric replay | Success after local persistence is confirmed. |
| Empty export | Success without a database write. |
| Trace or metric export with accepted and rejected items | Partial success with the rejected count, after accepted items commit. |
| All spans or points rejected, or a log export that cannot be encoded | `INVALID_ARGUMENT` with the cause. A log write is all-or-nothing. |
| Database or commit failure | `UNAVAILABLE`. Clients can retry. |
| Cancelled write or deadline exceeded | `CANCELLED` or `DEADLINE_EXCEEDED`. The outcome can be ambiguous if commit raced cancellation. |
| Message exceeds the wire or decompressed limit | `RESOURCE_EXHAUSTED`. Split or reduce the request before retrying. |
| Malformed protobuf | `INTERNAL` from the shared gRPC decoder. |

OTLP clients do not retry partial success responses. Failed writes preserve
existing records. [OTLP retry guidance](https://opentelemetry.io/docs/specs/otlp/)

## 🧪 Exercise the receivers

From the repository root, run:

```sh
make features-storage
make features feature=features/metrics/transport/grpc
```

The harness starts and stops the server. Storage features cover typed values,
exact times, retries and restarts for all three signals.
Inspect `test/reports/server.log` for log diagnostics.
See [development](development.md) for fixture details and the test harness.
