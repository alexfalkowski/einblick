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

Within each signal, exports can share identical resource and instrumentation
scope headers. Metric points can also share descriptors. Each reference
preserves its original context, including schema URLs. Expiring an older
record keeps any headers still used by retained records.

## 📝 Log support and delivery

The supported log contract is the decoded OTLP log schema pinned in [go.mod](../go.mod).
Storage preserves all its known log, resource and scope fields: typed bodies
and attributes, 64-bit integers, bytes, nested arrays/key-value lists, severity,
correlation IDs/flags, event names, dropped counts and schema URLs. Optional
resource/scope/body messages remain optional. Empty containers containing no
records do not create stored logs. Wire fields unknown to the pinned protobuf
are outside this support boundary.

DuckDB stores log times, severity number, trace and span IDs, and string
bodies in native columns. Binary Protobuf preserves typed attributes,
non-string bodies and other record fields. Resource and scope headers use
Protobuf JSON. Nanoseconds use exact `UBIGINT` columns. For event time, prefer
a nonzero `Timestamp`, then a nonzero `ObservedTimestamp`, then server receipt
time. Both original timestamps remain unchanged, and receipt time is stored
separately. [OTel log data model](https://opentelemetry.io/docs/specs/otel/logs/data-model/)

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
DuckDB stores IDs, timestamps, operation name, kind and status code in
native columns. Binary Protobuf preserves the remaining span fields.
Resource and scope headers use Protobuf JSON. Unknown wire fields remain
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
histograms support cumulative and delta temporality. DuckDB stores integer and
floating-point readings, flags and histogram counts in native columns. Queries
read typed attributes and recorded histogram buckets from compressed JSON.
A separate binary Protobuf payload preserves optional sums, minima, maxima,
exemplars with their correlation IDs and original gauge start times for replay.
The resource, scope and metric headers preserve the pinned OTLP context.

OTLP allows a histogram to omit both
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

## 📬 Signed events

Send structured CloudEvents 1.0 to internal `POST /events` with
`Content-Type: application/cloudevents+json` and a
[Standard Webhooks signature](https://github.com/standard-webhooks/standard-webhooks/blob/main/spec/standard-webhooks.md).
Use JSON for optional `data`. Omit `datacontenttype` or set it to
`application/json`. Binary mode and `data_base64` are unsupported.

This job event uses the time Einblick first receives it for search and
retention because the producer omitted `time`.

```json
{
  "specversion": "1.0",
  "source": "https://ci.example/jobs",
  "id": "run-42",
  "type": "example.job.completed",
  "subject": "build/42",
  "region": "eu",
  "data": {"status": "success"}
}
```

Types starting with `dev.cdevents.` or `dev.cdeventsx.` require a CDEvent
supported by the [pinned CDEvents SDK](../go.mod). Set
`data.context.specversion` to its `v05.SpecVersion`, currently `0.5.1`.
The envelope and CDEvent must agree on ID, source, type, subject ID and
occurrence time. A timestamp is required for these events.

## 🚀 Confirmed deployments

Infraops sends one of these CDEvents after confirming a rollout. Only these
types supply the deployment details and badges on Metrics charts.

| Confirmed action | `type` |
| --- | --- |
| Deploy | `dev.cdevents.service.deployed.0.3.0` |
| Upgrade | `dev.cdevents.service.upgraded.0.3.0` |
| Rollback | `dev.cdevents.service.rolledback.0.3.0` |

Use the exact OpenTelemetry `service.name` for `data.subject.id`. Include
`data.subject.content.environment.id` and `data.subject.content.artifactId`.
[CDEvents deployment events](https://github.com/cdevents/spec/blob/v0.5.1/continuous-deployment.md)

### Delivery and retries

For all event types, success confirms a local commit or an identical retained event
with the same source and ID. Retrying a retained event preserves the original
receipt time, including after restore. Changing the envelope, extensions or data
for that identity returns HTTP 409. Einblick returns HTTP 400 when it rejects
an invalid or unsupported event after decoding the envelope. The CloudEvents
SDK can return HTTP 500 if it cannot decode the envelope, for example when
the outer `time` is malformed. A database failure returns HTTP 503.

Use the exact field names above and omit unused links. The pinned SDK can
accept `specVersion` in place of `specversion`. Einblick keeps the original
JSON, so correcting the spelling on a retry can cause HTTP 409. A null entry
in `data.context.links` can cause HTTP 500. Correct the entry before retrying.

Einblick stores extensions and event data as separate JSON values.
Occurrence time controls the same retention window used for logs, metrics
and traces. With backups
enabled, an expired row stays on disk until a verified snapshot covers it.
[Configure webhook signing](configuration.md#-deployment-event-intake)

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
