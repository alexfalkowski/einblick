# ⚙️ Configuration

[← Back to README](../README.md)

Use [test/.config/server.yaml](../test/.config/server.yaml) as a complete example.
The [quickstart](../README.md#-quickstart) shows how to run it.

## 🦆 Local database

All three `duckdb` settings are required:

```yaml
duckdb:
  path: reports/recent.duckdb
  memory_limit: 64MiB
  threads: 1
```

`path` is an absolute database filename or one relative to the process working
directory. Its parent directory must already exist and be writable. In-memory
databases and DSN parameters are unsupported. Use a persistent mount for retained logs;
`test/reports/` is disposable. See [storage and recovery](operations.md#-log-storage-and-recovery)
for handling the database files across restarts.

`memory_limit` includes a unit and limits DuckDB's managed memory, not total
process memory. `threads` must be positive. The optional `spill_limit` bounds
DuckDB's temporary files on the database volume. Specify a size with a unit,
such as `32MiB`, or omit it to use DuckDB's default. The values above are
development settings, not production sizing recommendations.

## 💾 Daily DuckDB backups

Add `backup` to publish closed database snapshots to R2 and recover a missing
database file at startup. Use an existing workspace and allow only Einblick
and trusted administrators to read, traverse, write or replace it. Keep its
parent directories under trusted control. Assign an R2 prefix to this database
and start the cutover with an empty prefix.

Use a dedicated backup bucket or enforce write permissions on the backup prefix.
Allow only Einblick and trusted backup operators to create, modify or delete
objects there. Give other consumers read-only access. The publisher trusts the
capture timestamps and checksums written in this namespace.

Mount a separate quota-limited volume at `/staging` in production and size it
for one full database copy. Keep the live database, WAL and spill files on
`/data`. A staged snapshot awaiting upload continues to occupy staging space
during an R2 outage. Einblick creates private staging subdirectories by default
and can use group access granted by the volume mount. Verify that Einblick can
publish a snapshot after pod replacement.

```yaml
backup:
  workspace: /staging
  prefix: snapshots/v1
  restore_timeout: 2m
  r2:
    client:
      endpoint: https://ACCOUNT_ID.r2.cloudflarestorage.com
      timeout: 30s
    bucket: einblick
    region: auto
    access_key_id: file:/etc/secrets/einblick/r2-access-key-id
    secret_access_key: file:/etc/secrets/einblick/r2-secret-access-key
```

Set `backup.restore_timeout` to a positive duration that covers snapshot
discovery, download and verification at startup. It defaults to `15s`. Restore
honors the deadline where operations support cancellation. A blocked filesystem
sync or native DuckDB open can outlast it.

Set `backup.r2.client.timeout` to allow a full snapshot download in one HTTP
request at the available throughput. Size the data volume for the startup
download beside the live path as well as for the database, WAL and spill.
Apply R2 object expiration to the backup prefix in Infraops. The worker stages
snapshots under `snapshots/` in the workspace, in a separate directory for each
R2 endpoint, bucket and prefix.
[Backup operations](operations.md#-duckdb-snapshot-publication)
[Startup restore](operations.md#-restore-a-missing-duckdb-file)

## 🩺 Health checks

The `health` section requires a check interval and timeout:

```yaml
health:
  duration: 1s
  timeout: 1s
```

See [health endpoints](operations.md#-health) for what the checks establish.

## 🧭 Service catalog

Use the top-level `services` list to enable Metrics dashboards and offer
exact OpenTelemetry `service.name` values in Logs and Traces.

```yaml
services:
  - id: web
    display_name: Public website
    transports: [http]
    resource_attributes:
      deployment.environment.name: production
  - id: worker
    transports: []
```

Set `id` to the emitted `service.name`. List `http`, `grpc`, or both for
monitored server transports. An explicit empty list gives a worker runtime
charts with links to Logs and Traces. Each entry supplies both `id` and
`transports`. Each service ID and each transport within an entry must be
unique. Invalid entries fail startup.

`display_name` sets the service label in Metrics. `resource_attributes` narrows the
dashboard to exact string matches. YAML reads a plain scalar such as `24` as
the string `"24"` in this map. Use the string values your service exports.
If you include `service.name`, it must equal `id`.

All three views list services in configuration order. Metrics opens on the
first entry. Logs and Traces filter by exact service name, and their
**All services** option includes telemetry from every source.
[Development configuration](../test/.config/server.yaml)

## 📤 Self-telemetry

Set `telemetry.logger` to enable application logging to stdout. To make backup,
restore and expiration diagnostics searchable in Einblick, point the exporter at
the existing gRPC listener:

```yaml
telemetry:
  logger:
    kind: otlp
    protocol: grpc
    endpoint: localhost:9090
```

Use port `12000` with the development listener. Search for service `einblick`
in the Logs page. Query, OTLP intake and exporter diagnostics stay on stdout.
Startup and export failures remain visible in pod output. The listener can
close before the final export during shutdown. `telemetry.logger.export_timeout`
bounds the time spent exporting one batch, including retries.

To retain Einblick's own spans, point `telemetry.tracer` at the same gRPC listener
and set `trace-origin` to the service name.

```yaml
telemetry:
  tracer:
    kind: otlp
    protocol: grpc
    endpoint: localhost:9090
    headers:
      trace-origin: einblick
```

If you set `SERVICE_NAME`, use `trace-origin: env:SERVICE_NAME` to match it.
Set the header before enabling self-export so Einblick can store its own batches
without generating another export span. The internal gRPC listener trusts callers
to reserve `trace-origin` and `metrics-origin` for Einblick's own batches.
A relay should forward the corresponding header only on those batches.

The development configuration exports to `localhost:12000`. Open the Traces page
and filter by service `einblick` to find sampled browser requests, query API
calls, client `TraceService/Export` calls and their DuckDB spans.
Search for `sql.duckdb.migrate` on the Traces page to see startup schema checks
and any applied migrations in a single waterfall. Update saved searches that
use `duckdb.migrate`. If your telemetry pipeline filters by instrumentation
scope, use `github.com/pressly/goose/v3/sql` for new migration spans. Older
spans retain the `duckdb.migrate` operation and `github.com/pressly/goose/v3` scope.
Exported spans commit before acknowledgement. The listener can close before
the last span batch is delivered during shutdown.

To retain Einblick's own metrics, point `telemetry.metrics` at the same gRPC
listener and set `metrics-origin` to the service name.

```yaml
telemetry:
  metrics:
    kind: otlp
    protocol: grpc
    endpoint: localhost:9090
    headers:
      metrics-origin: einblick
```

If you set `SERVICE_NAME`, use `metrics-origin: env:SERVICE_NAME`. A relay that
sends the metrics back to Einblick must forward this header. Einblick skips
request telemetry for these marked exports, including instrumentation of
their DuckDB writes. It acknowledges supported points after they commit.
The listener can close before the final metrics batch is delivered during
shutdown. The development configuration exports to port `12000` every second
with a one-second timeout for each scheduled export. HTTP hostnames and ports
can produce distinct histogram series that repeat in cumulative exports.
Discover the stored instruments with `ListMetrics` filtered to
`service: einblick`. Use `kind: prometheus` when you want a scrape endpoint.
[Metric query API](queries.md#-query-metric-series-through-the-api)

See [telemetry ingestion](ingestion.md) for delivery semantics and request failures.

## 🔎 Local telemetry queries

Page size, interval length and timeout are required:

```yaml
queries:
  max_results: 100
  max_range: 168h
  timeout: 30s
  retention: 168h
```

`max_results` bounds each log or trace search page and supplies its size when omitted or zero.
It must be positive and leave room for the extra row used to detect another
page. `max_range` bounds explicit event-time intervals. Trace ID lookups
return all retained spans for the selected ID in one response. `timeout`
covers queue waits and database work. Both durations must be positive. Einblick
allows one active query across log search, activity and trace search or
lookup on the shared DuckDB engine.

`retention` is the rolling event-time window for log and trace searches and local
expiration.
It defaults to seven days (`168h`). Use a shorter positive duration for
retention testing. Changing the window applies to subsequent searches and
expiration passes. Increasing it makes older records searchable if they are
still present locally. R2 object-age retention is configured separately.

These are development tuning values, not measured production capacity. The
development HTTP timeout is shorter than the query budget and can end a request
earlier. Align the transport and query budgets for the intended installation.
DuckDB's configured memory and thread settings also apply to reads. See
[log and trace queries](queries.md) for filtering, pagination and failure behavior.
