# ⚙️ Configuration

[← Back to README](../README.md)

Use [test/.config/server.yaml](../test/.config/server.yaml) as a complete example. The [quickstart](../README.md#-quickstart) shows how to run it.

## 🔐 Browser access

**Before upgrading**, serve the site over HTTPS and add browser accounts, a session store and Casbin grants. Without a store, investigation routes return HTTP 401 and no sign-in page is registered. A signed-in user without a matching grant receives HTTP 403.

Replace the inline `session.users` list with a private htpasswd file. For each account, read the existing `password_hash` source and write one `name:bcrypt-hash` line. Keep the usernames unchanged so the existing Casbin grants still apply. An empty file denies all sign-ins.

Use bcrypt with a cost of at least 10. Check each account after provisioning because the server can start with an unusable hash. [Manage go-service accounts](https://github.com/alexfalkowski/go-service/blob/v4.13.0/docs/tokens.md#add-reset-or-revoke-an-account)

Merge this example into the existing `transport.http` settings. Keep the [query API token](#-query-api-authentication) configuration.

```yaml
transport:
  http:
    session:
      users:
        kind: htpasswd
        source: file:/etc/secrets/einblick/users.htpasswd
      idle_timeout: 30m
      lifetime: 8h
      store:
        kind: ttlcache
```

Go-service embeds the Casbin RBAC model. **Before upgrading**, remove `transport.access.model` and replace each operation and trailing `invoke` in your policy with a named permission. Browser sessions and API tokens share the [policy file](#-query-api-authentication).

Each page uses one permission for the page, searches and activity fragments. The home redirect and the landing page after sign-in use `site:logs`. Sign-out requires `site:sign-out`.

Copy the role definitions from the [example policy](../test/fixtures/access_policy.csv) and replace the test memberships with your own. A `p` row grants a permission to a role or subject. A `g` row assigns a role to a subject.

```csv
g, user:alice, role:viewer
g, service:reports, role:query
g, service:collector, role:exporter
```

| Role | Permissions |
| --- | --- |
| `role:viewer` | `site:logs`, `site:metrics`, `site:traces`, `site:events`, `site:sign-out` |
| `role:query` | `logs:read`, `metrics:read`, `traces:read` |
| `role:exporter` | `logs:write`, `metrics:write`, `traces:write` |

The in-memory store loses sessions on restart. In this example, a session expires after 30 minutes of inactivity or 8 hours total. Automatic refresh counts as activity. The browser needs JavaScript to send the CSRF header on sign-in and sign-out. [go-service browser sessions](https://github.com/alexfalkowski/go-service/blob/v4.13.0/docs/tokens.md#browser-sessions)

## 🔑 Query API authentication

When HTTP is enabled, Einblick requires an opaque token registry at startup. Replace the inline `transport.http.token.opaque.tokens` list with a private CSV registry. Remove the old `transport.http.token.kind` and `transport.access.model` keys. Keep the Casbin policy separate from the registry. Without a matching grant, a valid token receives HTTP 403.

```yaml
transport:
  access:
    policy: file:/etc/einblick/access_policy.csv
  http:
    token:
      opaque:
        registry:
          kind: csv
          source: file:/etc/secrets/einblick/http-tokens.csv
```

Use this exact header in `http-tokens.csv`. Copy each ID and subject and replace `<issued hash>` with the 64 hexadecimal characters of the complete token's SHA-256 digest. Keep the service name, IDs and digests unchanged so clients can keep their existing tokens.

```csv
id,subject,hash,expires_at
reports,service:reports,<issued hash>,
```

Preserve each expiry as an RFC 3339 timestamp in UTC ending in `Z`. Keep the trailing comma for tokens without an expiry. To migrate `tokens: []`, use a file containing only the header. This denies all HTTP API queries.

**Review existing grants before restarting.** Each read permission covers every query for that signal over HTTP and authenticated gRPC. If both token registries identify the same subject, the grant applies on both transports. For example, `traces:read` allows both `ListTraces` and `GetTrace`.

To restrict `service:reports` to log queries, omit its `role:query` membership and grant it only this permission in `access_policy.csv`.

```csv
p, service:reports, logs:read
```

Keep the bearer token with the client. Restart Einblick after changing accounts, the registry or the policy. [Calling the API](queries.md#-authenticate-api-requests)

Keep the gRPC listener internal. By default, queries and OTLP ingestion require no token. If you enable gRPC authentication, configure a separate CSV registry under `transport.grpc.token.opaque.registry` using the same format. Grant OTLP exporters write access only for the signals they send. For example, a logs-only collector needs just `logs:write`.

## 🦆 Local database

Set the database path, memory limit and thread count.

```yaml
duckdb:
  path: reports/recent.duckdb
  memory_limit: 64MiB
  threads: 1
  expiration_batch_size: 25000
```

`path` is an absolute database filename or one relative to the process working directory. Its parent directory must already exist and be writable. In-memory databases and DSN parameters are unsupported. Use a persistent mount for retained telemetry. The quickstart’s `test/reports/` directory is disposable. See [storage and recovery](operations.md#-local-storage-and-recovery) for handling the database files across restarts.

`memory_limit` includes a unit and limits DuckDB's managed memory, not total process memory. `threads` must be positive. The optional `spill_limit` bounds DuckDB's temporary files on the database volume. Specify a size with a unit, such as `32MiB`, or omit it to use DuckDB's default. Use the [workload measurements](operations.md#-combined-workload-sizing) when sizing an installation.

Set `duckdb.expiration_batch_size` to a positive integer to limit how many expired records DuckDB removes per transaction. The default is 25,000. The same limit applies separately to log records, spans, metric points and deployment events, with or without backups. Smaller batches give ingestion more chances to commit and can increase total cleanup time. [Expiration and backup verification](operations.md#-duckdb-snapshot-publication)

## 💾 Daily DuckDB backups

Add `backup` to publish compressed DuckDB snapshots to R2 and recover a missing database file at startup. Use an existing workspace and allow only Einblick and trusted administrators access to it and its parent directories. Assign a dedicated R2 bucket or prefix to this database, empty at cutover. Only Einblick and trusted backup operators may modify its objects. Give other consumers read-only access. Publication trusts capture timestamps and checksums written in this namespace.

Mount a separate quota-limited volume at `/staging` in production. Allow space for one full database copy plus its compressed snapshot during capture and expiration. Keep the live database, WAL and spill files on `/data`. The staged compressed snapshot continues to occupy space during an R2 outage. Einblick creates private staging subdirectories by default and can use group access granted by the volume mount. Verify that it can publish after pod replacement.

```yaml
backup:
  workspace: /staging
  prefix: snapshots/v1
  compressor: zstd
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

Set `backup.compressor` to `zstd` (the default), `s2`, or `snappy`. New snapshots end in `.duckdb.zstd`, `.duckdb.s2`, or `.duckdb.snappy`, respectively. Restart Einblick with the new setting to change the codec for future captures. Restore and staged retries use the codec in each snapshot's filename.

Set `backup.restore_timeout` to a positive duration that covers snapshot discovery, download, decompression and verification at startup. It defaults to `15s`. Restore honors the deadline where operations support cancellation. A blocked filesystem sync or native DuckDB open can outlast it.

Set `backup.retry_delay` to a positive duration to change the first retry after a failed publication pass and the pause before an overdue capture after staged recovery. It defaults to `1m`. The worker caps the delay at `15m`, including as backoff grows on consecutive failures.

Set `backup.r2.client.timeout` to allow a full snapshot download in one HTTP request at the available throughput. When `backup.r2.client.retry` enables retries, they cover reads and multipart aborts with a known upload ID. Size the data volume for the unpacked snapshot beside the live path as well as for the database, WAL and spill. The worker stages snapshots under `snapshots/` in the workspace, in a separate directory for each R2 endpoint, bucket and prefix. [Backup operations](operations.md#-duckdb-snapshot-publication) [Startup restore](operations.md#-restore-a-missing-duckdb-file)

Infraops applies object expiration and incomplete multipart upload cleanup to the entire R2 bucket. Use a dedicated bucket if other prefixes need different retention. [Configure the Infraops lifecycle rule](https://github.com/alexfalkowski/infraops/blob/master/docs/providers.md#-r2-object-expiration)

## 🚀 Deployment event intake

Einblick requires go-service `hooks` for signed deployment intake. Startup fails if `hooks` is omitted. Exclude `POST /events` from public browser ingress and allow Infraops to reach it over the internal HTTP service.

```yaml
hooks:
  key: infraops
  secrets:
    infraops: file:/etc/secrets/einblick/infraops-webhook
```

Use the same Standard Webhooks secret on both sides. During rotation, the receiver accepts signatures from every configured secret. Deployment events use `queries.retention`, just like logs, metrics and traces. The development and test profiles share a public signing fixture. Use an installation-specific secret when configuring a service instance. [Deployment event format and responses](ingestion.md#-confirmed-deployments)

## 🩺 Health checks

Set `health.duration` to the interval between checks and `health.timeout` to the time allowed for each check. Both settings require positive durations. The development configuration uses `1s` for each. [Health endpoints](operations.md#-health)

## 🧭 Service catalog

Use the top-level `services` list to enable Metrics dashboards and offer exact OpenTelemetry `service.name` values in Logs and Traces.

```yaml
services:
  - id: web
    display_name: Public website
    transports: [http]
    metrics_interval: 1m
  - id: worker
    transports: []
    metrics_interval: 2m
```

Set `id` to the emitted `service.name`. List `http`, `grpc`, or both for monitored server transports. An explicit empty list gives a worker runtime charts with links to Logs and Traces. Each entry requires `id`, `transports` and `metrics_interval`. Each service ID and each transport within an entry must be unique. Invalid entries fail startup.

`display_name` sets the service label in Metrics. By default, the dashboard includes all instances with the configured `service.name`. Select an **Instance ID** in Metrics to see only workers with that ID.

Before upgrading, set `metrics_interval` on every entry, including Einblick. Startup fails if the value is missing, zero or negative. Match the service's `telemetry.metrics.interval` and update both when the export interval changes. The catalog value sets the minimum chart bucket width for current and historical ranges. It does not change how often a service exports metrics. [Chart resolution](queries.md#-time-ranges-and-refresh-in-the-browser)

All three views list services in configuration order. Metrics opens on the first entry. Logs and Traces filter by exact service name, and their **All services** option includes telemetry from every source. [Development configuration](../test/.config/server.yaml) · [Linked investigation](queries.md#-investigate-a-request-across-signals)

## 📤 Self-telemetry

Configure `telemetry.logger` with `kind: otlp` and point it at Einblick's loopback gRPC listener. Einblick writes application logs to both stdout and that listener. You can send traces and metrics there as well. This example uses the development listener.

```yaml
telemetry:
  logger:
    kind: otlp
    protocol: grpc
    endpoint: localhost:12000
    headers:
      log-origin: einblick
  tracer:
    kind: otlp
    protocol: grpc
    endpoint: localhost:12000
    headers:
      trace-origin: einblick
  metrics:
    kind: otlp
    protocol: grpc
    endpoint: localhost:12000
    headers:
      metrics-origin: einblick
```

Set each origin header to the running service name. Use `env:SERVICE_NAME` as the value when your deployment sets that variable. The internal listener trusts these headers and suppresses request instrumentation on matching exports. Diagnostics for a marked export, including a failed write, go to stdout. Without a matching `log-origin`, each log export can generate another log export. A relay forwarding self-telemetry must preserve the matching header. [Upgrading an existing deployment](operations.md#-deployment)

At `info`, successful HTTP and gRPC requests include intake or query results in one summary on stdout and in OTLP. A valid unsampled trace suppresses routine successes. Requests without a valid trace follow the log level. Warnings, errors and explicit backup, restore and expiration messages still follow the log level independently of trace sampling. Use metrics for totals across all requests.

| Signal | What to look for |
| --- | --- |
| Logs | Filter by service `einblick` and use `request_id` to correlate request summaries and failures. Check stdout for marked self-export receipts and exporter failures. |
| Traces | Filter by service `einblick` for sampled browser and API requests. Search for `sql.duckdb.migrate` to see startup schema checks and migrations, or `sql.duckdb.backup` to see snapshot publication. |
| Metrics | Discover instruments with `ListMetrics` filtered to service `einblick`. Hostnames and ports can produce distinct histogram series. Use `kind: prometheus` to expose a scrape endpoint. |

For those DuckDB root spans, the trace results show `migrate` and `backup`. Their full instrumentation scopes are `github.com/alexfalkowski/einblick/duckdb/migrate` and `github.com/alexfalkowski/einblick/duckdb/backup`, respectively.

The development configuration sends all three signals to port `12000`. `telemetry.logger.export_timeout` bounds each log batch export, including retries. Shutdown can close the listener before the final batch arrives. [Development configuration](../test/.config/server.yaml) · [Metric query API](queries.md#-query-metric-series-through-the-api)

## 🔎 Local telemetry queries

Set the concurrency limit, page size, maximum interval and timeout. All four settings are required.

```yaml
queries:
  concurrency: 1
  max_results: 100
  max_range: 168h
  timeout: 30s
  retention: 168h
```

- `concurrency` limits active local queries across Logs, Metrics, Traces and Events. Set it to a positive integer. Use `1` to preserve the previous limit. Ingestion writes use no query slots, but they share CPU and memory with searches. Check ingestion latency and memory use before raising the limit.
- `max_results` is both the default and the maximum page size for log, trace, metric and deployment event queries. Logs, Traces and Events reject larger values. Metric discovery and series queries cap them. Trace ID lookups return all retained spans for the ID in one response.
- `max_range` bounds explicit intervals. `timeout` covers queue waits and database work. Set positive durations and align the query budget with the transport deadlines. The development HTTP timeout can end a request before the query deadline.
- `retention` sets the rolling event-time search and expiration window for logs, metrics, traces and deployment events. It defaults to seven days (`168h`). Use a shorter positive duration for retention tests. A longer window exposes older rows that are still on disk. R2 object-age expiration is configured separately.

[Browser and API query behavior](queries.md)
