# 🛠️ Operations

[← Back to README](../README.md)

## 🩺 Health

| HTTP endpoint | Meaning |
| --- | --- |
| `/einblick/healthz` | External and DuckDB connectivity. Returns HTTP 503 if either check fails. |
| `/einblick/livez` | Process liveness, independent of the database. |
| `/einblick/readyz` | Database connectivity after startup recovery and migrations. |

The gRPC health service `einblick` uses the same database check as readiness.
Startup and scheduled DuckDB checks skip SQL spans and operation metrics.
DuckDB pool metrics remain available.
Readiness does not establish free disk space or writable capacity.
With the development configuration:

```sh
curl --fail http://localhost:11000/einblick/readyz
```

## 🦆 Log storage and recovery

Set [the database path](configuration.md#-local-database) on a writable persistent
mount, for example `/data/recent.duckdb`. Retain the database, adjacent WAL and
spill files together across restarts. Stop the service before moving them.
A locked database file fails startup; the previous process must close it before
a replacement can open it for writing.

On restart, Einblick recovers DuckDB and applies pending migrations before
accepting traffic. Keep the volume to recover acknowledged logs and spans.

Disk write failures return retryable `UNAVAILABLE`. Restore writable capacity
and allow clients to retry. Repeated log exports can produce duplicate records.
Look for `component=logs` and `component=traces` diagnostics to distinguish
successful exports from storage failures. [Span replay rules](ingestion.md#-trace-support-and-delivery)

Recent-log reads use the same recovered database; see
[query scope, pagination and failures](queries.md). A query failure does not
mean that previously acknowledged logs were discarded.

Pending schema migrations run automatically at startup. A failed migration
rolls back its own changes; earlier successful migrations remain applied.
Repair the reported cause and restart to retry. Do not manually advance recorded
versions to bypass an error. The trace migration runs on startup for log-only
databases, including those restored from a verified snapshot. During development,
a snapshot that reports the log-only schema but already contains objects needed
by the trace migration can be installed and then fail startup. Restarts retry
migration on that local file. Updating the R2 copy alone will not retry restore.

An older binary refuses a database with a newer schema. There is no automatic
schema downgrade, so use a binary that supports the stored schema. Deleting the
database to bypass this check loses the retained logs and spans.

## 💾 DuckDB snapshot publication

With [backups configured](configuration.md#-daily-duckdb-backups), the worker
checks the newest completed snapshot in the background after startup. It takes
a copy when there is no backup or the most recent capture is at least 24 hours
old. It resumes an interrupted upload to the same R2 endpoint, bucket and
prefix. A failed attempt is retried on the next daily run or after a restart.
An intentional reset uses a fresh database file and a separate empty R2
prefix. Staged snapshots for the previous destination remain in the workspace.
Allow room for another full copy when reusing the workspace, or move the old
`snapshots/` directory to another volume while Einblick is stopped.

A snapshot object key contains its UTC capture timestamp and the SHA-256 of
the closed DuckDB copy. Discovery checks that checksum before accepting a
marked or unmarked upload. The `.duckdb.sha256` marker contains the verified
checksum and R2 ETag on separate lines. A snapshot counts toward the daily schedule
when both values match the `.duckdb` object after marker verification. The
worker checks newer candidates first and writes a marker only after
verifying the uploaded database bytes. It can verify and mark an intact
upload from R2 even when a staged retry of that upload fails or staging
becomes unavailable. The worker validates the workspace and clears abandoned
captures in the background. If validation fails, `DuckDB backup failed` reports
the cause while Einblick continues ingesting and serving queries from the local
database. Repair staging before the next daily attempt or restart Einblick to
retry immediately. The worker also reports retry and cleanup failures and
defers new captures until those operations succeed. If a newer candidate
is unreadable, discovery can still verify an older one and report both its
capture time and the read error. Discovery uses a separate R2 circuit breaker
from staged retries. A failed read-back of a staged snapshot's database or
marker leaves the staged file and key available for retry when the remote
checksum metadata still matches. The worker skips invalid markers and objects
that expire or change during verification. Invalid objects stay at their original keys.
Only capture times at or before the current time count toward the daily schedule.
`component=backup` diagnostics report the latest known verified capture time
and age, including on failure.

The staging volume holds one full copy. If a separate R2 read confirms that
an unmarked object's bytes differ from the SHA-256 in its key, retain the
staged copy and have a trusted backup operator remove the corrupt R2 object.
The worker can then publish the retained copy at the same key.

The search cutoff advances independently of backups. After verification, the
worker deletes expired rows covered by that staged copy and reclaims their
unused scope and resource rows. On a staged retry with an existing marker, the
worker reads and verifies the marked database bytes before expiration. A failed
read-back keeps staging and live rows for retry. An expired record committed after
capture stays local until a later verified snapshot covers it. If only the
remote copy survives, the worker can confirm the backup and defer expiration to
a later capture. An unreadable staged copy reports `log expiration skipped` and the
worker clears the stage after confirming the remote copy. When local expiration
fails, look for `log expiration failed` or `span expiration failed` to identify
the affected signal and the storage error. The next scheduled snapshot
can cover the rows still on disk. An R2 outage can grow the database and
staging requirement while retained queries and ingestion use the live file.
Watch the last verified capture age and free space on both volumes.

When backup is disabled, the local worker expires old rows at startup and
daily. DuckDB reuses space as checkpoints reclaim it. Size the data volume for
the file's high-water mark, WAL and spill.

Stop Einblick before replacing the staging volume. After restart, check the
backup logs for the result. During graceful shutdown, Einblick cancels active
uploads and requests a multipart abort. A stalled abort can consume the
shutdown budget.

## ♻️ Restore a missing DuckDB file

When `backup` is configured, start Einblick with a missing DuckDB file on a
writable data volume and the original R2 bucket and prefix. Einblick lists
the prefix and selects the newest completed snapshot by capture time. A
completed snapshot has both the database object and its verification marker.
Recovery includes completed snapshots dated ahead of the replacement host's
clock.
When R2 confirms there are no completed snapshots, Einblick initializes an
empty database. If the configured local database exists, Einblick opens it
directly and the backup worker checks R2 in the background.

Allow space on the data volume for the full download. Einblick streams the
snapshot beside the live path, verifies its SHA-256 and R2 ETag, checks the
required DuckDB tables, columns and migration history read-only, then installs
the file atomically. The service applies pending migrations and becomes ready after
recovery. `DuckDB snapshot restored` records the recovered capture time.
If the original volume is lost, logs committed after that capture may be
unrecoverable.

`DuckDB restore failed` in the startup output identifies failures such as R2
access errors, an invalid snapshot or an unsupported schema. Repair the
reported cause and restart. Use a binary that supports the captured schema.
If the configured path is a dangling symlink, repair the link to an existing
database or configure a writable recovery path on the replacement volume.
If a WAL remains beside a missing database, preserve it for investigation and
restore on a fresh volume. An interrupted download is cleared on the next
startup. Keep `<database>.restore` and `<database>.restore.lock` reserved for
Einblick while it uses the data volume.

## ⬆️ Upgrade to v2

The v2 cutover starts with empty `/data` and `/staging` volumes and an empty R2
backup prefix. Remove the `archive` configuration. To enable `backup`, mount
the separate quota-limited `/staging` volume and size it for a full database
copy. Wiping v1 storage deletes the pre-cutover logs. The new service searches
logs ingested after the cutover.

Go clients upgrading the generated bindings import
`github.com/alexfalkowski/einblick/v2/api/einblick/v1`. The full RPC method is
`/einblick.v1.Service/ListLogs` over gRPC and HTTP RPC.

## 🚢 Deployment

Use the [project container build](development.md#-container-builds) to package
DuckDB's native runtime requirements. The data directory must be writable by
the service's runtime user.

Deployment settings live in the [application definitions](https://github.com/alexfalkowski/infraops/blob/master/area/apps/apps.hjson)
and [Einblick configuration](https://github.com/alexfalkowski/infraops/blob/master/area/apps/lean/einblick.yaml).
See [CircleCI](../.circleci/config.yml) for the release workflow.

If the deployment already sends its own spans back to Einblick, update its
exporter configuration before starting pods that trace client
`TraceService/Export` calls. The production image provides `SERVICE_NAME`, so set
`trace-origin: env:SERVICE_NAME` under `telemetry.tracer.headers`. This keeps
self-exports from generating a feedback loop. [Self-telemetry configuration](configuration.md#-self-telemetry)
