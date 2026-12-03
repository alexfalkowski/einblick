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

```mermaid
sequenceDiagram
    accTitle: Successful OTLP exports
    accDescr: Accepted logs, metrics and spans commit locally before acknowledgement. Empty exports skip the write. Snapshot publication runs independently.
    participant C as OTLP client
    participant E as Einblick
    participant D as DuckDB
    C->>E: Export over gRPC
    alt Export contains accepted records
        E->>D: Write records and context<br/>in one transaction
        D-->>E: Commit succeeded
        E-->>C: Success after local commit
    else Empty export
        E-->>C: Success without a write
    end
```

Use [recent-log queries](queries.md) to read acknowledged logs. Look for
`component=logs` diagnostics for committed-record counts and write failures.
Use the gRPC response's request ID to find the corresponding diagnostic. These
diagnostics omit the incoming log payload. The request writes directly to local
storage and succeeds independently of background snapshot publication.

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
OTLP unsigned range. Past events outside local retention can commit and remain
eligible for backup, while local searches exclude them. [Log retention](operations.md#-duckdb-snapshot-publication)

Repeated exports create additional records, including identical logs. There is
no deduplication index or time horizon. A lost response or ambiguous commit may
therefore lead to duplicates when the client retries. Success promises recovery
on the intact local data path, without protecting against volume loss. See
[recovery and compatibility](operations.md#-log-storage-and-recovery).

Use `info` or `debug` logging to see log receipts on stdout. You can also
[send Einblick's application logs through OTLP](configuration.md#-self-telemetry).

## 🔗 Trace support and delivery

Einblick stores completed spans independently, including spans whose parents
have yet to arrive. The pinned OTLP schema preserves trace and span IDs, status,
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
| Valid log export | Empty response after local commit, without partial success. |
| Valid empty log request | Empty response, without a database write or partial success. |
| Log database, disk, statement or commit failure | `UNAVAILABLE`; retryable, with no successful acknowledgement. |
| Log content that cannot be represented by the pinned protobuf JSON encoder | `INVALID_ARGUMENT`; permanent failure. |
| Cancelled or expired log write | `CANCELLED` or `DEADLINE_EXCEEDED`; the outcome may be ambiguous if commit raced cancellation. |
| Valid trace export or identical replay | Empty response after local persistence is confirmed. |
| Valid empty trace request | Empty response without a database write. |
| Trace export with both accepted and rejected spans | Partial success with the rejected-span count after accepted spans commit. |
| Trace export with every span rejected | `INVALID_ARGUMENT`; invalid primary IDs, missing timestamps, end before start, or changed copies of retained spans. |
| Trace database or commit failure | `UNAVAILABLE`; retryable. Cancellation and deadline responses follow the log behavior. |
| Valid metric export or identical replay | Empty response after local persistence is confirmed. |
| Valid empty metric request | Empty response without a database write. |
| Metric export with accepted and rejected data points | Partial success with the rejected-point count after accepted points commit. |
| Metric export with every data point rejected | `INVALID_ARGUMENT` with the cause. |
| Metric database or commit failure | `UNAVAILABLE`. Cancellation and deadline responses follow the log behavior. |
| Message larger than the configured wire or decompressed limit | `RESOURCE_EXHAUSTED`; split or reduce the request. |
| Malformed protobuf | `INTERNAL` from the shared gRPC decoder. |

Each log write succeeds or fails as a whole. Retry `UNAVAILABLE`. OTLP clients
do not retry partial success responses. For
`RESOURCE_EXHAUSTED`, reduce the request size before resending. Failed writes
preserve existing records. [OTLP retry guidance](https://opentelemetry.io/docs/specs/otlp/)

## 🧪 Local client example

From the repository root, run:

```sh
make features-storage
make features feature=features/metrics/transport/grpc
```

The harness starts and stops the server. Storage features cover typed values,
exact times, retries and restarts for all three signals.
Inspect `test/reports/server.log` for log diagnostics.
See [development](development.md) for fixture details and the test harness.
