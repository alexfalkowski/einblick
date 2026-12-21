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

## 🦆 Local storage and recovery

Keep the database, adjacent WAL and spill files together on a writable
persistent volume, such as `/data`. Stop Einblick before moving them.
Only one process may write to the database. An existing lock can prevent
replacement startup until the previous process closes the file.
[Database configuration](configuration.md#-local-database)

Einblick recovers committed logs, metric points and spans and applies
pending migrations before accepting traffic. Disk write failures return
retryable `UNAVAILABLE`. Restore writable capacity and let clients retry.
Repeated log exports can create duplicates. Check `component=logs`,
`component=metrics` and `component=traces` on stdout for storage errors.
[Ingestion and retry behavior](ingestion.md)

A failed migration rolls back its own changes and keeps earlier migrations
applied. Repair the reported cause and restart. Advancing the version by hand
can leave the database inconsistent. If a restored snapshot has a migration
conflict, a restart retries against the installed local file. To restore a
corrected snapshot, start with an empty replacement volume.

An older binary refuses a newer database schema. Use a binary that supports
the stored schema. Deleting the database to bypass the check loses retained
telemetry. [Startup restore](#-restore-a-missing-duckdb-file)

## 💾 DuckDB snapshot publication

With backups enabled, the worker checks R2 after startup and daily. It
captures the database if no verified snapshot exists or the newest capture
is at least 24 hours old. It resumes staged uploads to the same R2 endpoint,
bucket and prefix. After verifying a staged copy, the worker waits
`backup.retry_delay` before starting any overdue fresh capture in a separate
pass. The same delay applies after the first failure. It defaults to one minute,
doubles on consecutive failures up to 15 minutes, and resets after a successful
pass. Restart still triggers an immediate check.
[Backup configuration](configuration.md#-daily-duckdb-backups)

The worker makes a consistent DuckDB copy in the staging workspace, compresses
it with `backup.compressor`, and uploads the compressed file to R2. The object
key contains the UTC capture time and SHA-256 of the compressed bytes, followed
by `.duckdb.<codec>`. The worker reads back the object, verifies its checksum,
and writes an adjacent `.sha256` marker containing the checksum and R2 ETag.
The publisher checks newer candidates first, skips invalid or changed objects,
and can verify an intact upload even if staging is unavailable. Only
verified captures at or before the current time count toward the daily schedule.
A negative `age` in the verification log means the staged copy's capture time
is ahead of the worker's clock. If a fresh capture was due, the worker still
takes it on the follow-up pass even if the clock catches up to the staged copy.
If R2 listing fails, the failure log reports the capture time and current age
of the last known verified backup, when the worker has verified one during this run.
After a restart during an R2 outage, check earlier `DuckDB backup verified`
logs for the capture time. Once R2 is reachable, the worker can discover the
verified capture from the object key and marker.

| Situation | What to check or do |
| --- | --- |
| Backup failed | Check `component=backup` for the latest verified capture age and error. Search Traces for `sql.duckdb.backup` to inspect a publication pass. Repair R2 access, staging or capacity and look for `DuckDB backup verified` after the next retry. |
| Confirmed corrupt unmarked object | Retain the staged copy. Have a trusted backup operator remove the bad object after a separate read confirms its bytes differ from the key’s SHA-256. The worker can then retry at the same key. |
| Intentional reset | Use a fresh database file and an empty R2 prefix. Previous backups follow their lifecycle policy. Old staged copies can occupy space. Move them off staging while Einblick is stopped or allow room for both copies. |
| Staging replacement or shutdown | Stop Einblick before replacing staging. Confirm the next publication in the backup logs. A multipart abort during graceful shutdown can consume the shutdown budget. |

If R2 starts a multipart upload and the response with the upload ID is lost,
the bucket lifecycle rule clears that incomplete upload. Einblick keeps the
staged snapshot for retry.

The search cutoff advances even when R2 is unavailable. With backup enabled,
Einblick expires only rows covered by a verified staged copy. It verifies the
remote bytes again before using an already-marked staged copy for expiration.
Failed verification keeps the staged file and live rows for retry. Rows
committed after capture stay until a later backup covers them. If only the
remote file is available, publication can be confirmed while expiration
waits for a later capture.

Watch available space on both volumes during an outage. A failed local
expiration logs the signal that failed. The affected rows stay eligible for
the next normal expiration pass. With backups enabled, that requires a usable,
verified staged copy. `log expiration skipped` can indicate an unreadable
staged copy after the remote copy was confirmed. With backups disabled,
Einblick runs expiration at startup and daily. DuckDB reuses space after
checkpoints. Size the volume for the database high-water mark, WAL and spill.

## ♻️ Restore a missing DuckDB file

When `backup` is configured, start Einblick with a missing DuckDB file on a
writable data volume and the original R2 bucket and prefix. Einblick lists
the prefix and selects the newest completed compressed snapshot by capture
time across the supported formats. A completed snapshot has both a
`.duckdb.<codec>` object and its matching verification marker. Einblick
selects the decoder from the object suffix.
Recovery includes completed snapshots dated ahead of the replacement host's
clock.
When R2 confirms there are no completed snapshots in a supported format,
Einblick logs `No completed DuckDB snapshot found in R2` and initializes an
empty database. Restore and staged retries skip older `.duckdb` and
`.duckdb.zst` files.
If the configured local database exists, Einblick opens it directly and the
backup worker checks R2 in the background.

Allow space on the data volume for the unpacked database. Einblick streams the
snapshot beside the live path and decompresses it during download.
It verifies the stored object's SHA-256 and R2 ETag, then checks the required
DuckDB tables, columns, log ID defaults and migration history read-only.
It then installs the file atomically. The service applies pending migrations and
becomes ready after recovery. `DuckDB snapshot restored` records the recovered
capture time.
If the original volume is lost, telemetry committed after that capture may be
unrecoverable.

`DuckDB restore failed` in the startup output identifies failures such as R2
access errors, an invalid snapshot or an unsupported schema. Repair the
reported cause and restart. Use a binary that supports the snapshot format and
captured schema.
If the configured path is a dangling symlink, repair the link to an existing
database or configure a writable recovery path on the replacement volume.
If a WAL remains beside a missing database, preserve it for investigation and
restore on a fresh volume. An interrupted download is cleared on the next
startup. Keep `<database>.restore` and `<database>.restore.lock` reserved for
Einblick while it uses the data volume.

## 📏 Combined workload sizing

A local Linux ARM64 Docker run before v3 used uncompressed snapshots and the release binary from `make build`,
500 mCPU, a 512 MiB container limit, one Go processor, and DuckDB at 256 MiB
with one thread. The query deadline was five seconds and the S3 client
timeout was 30 seconds. The bucket was disposable Floci with signatures
enabled.

The run loaded 240,000 synthetic 1 KiB log bodies at 2.88-second event-time
spacing, 60,000 spans at 11.52-second spacing, and four metric series sampled
every 30 seconds for 92,160 points. Eight days of event times filled the
seven-day window and supplied one day for expiration. An initial object-store
configuration error left local ingestion available. The successful publication
run reused that volume and sent 1,300 logs, 260 spans, and 104 points in 286
acknowledged batches over about 56 seconds. Export p95 latencies were 0.39 s,
0.40 s, and 0.29 s respectively.

| Operation during ingestion and snapshot work | Observed result |
| --- | --- |
| First log page, 30 records | 0.03–0.40 s |
| Negative full-window text search | 3.41–3.50 s for two completed searches, with one HTTP 504 at 5.10 s |
| Log activity | 0.10–0.22 s |
| First trace page, 30 summaries | 1.28–1.50 s |
| Metric discovery, rate, and histogram percentiles | 0.11–0.41 s, 0.61–2.19 s, and 2.41–3.29 s respectively |

The live volume peaked at 390 MiB, with sampled peaks of 353 MiB for DuckDB,
2.31 MiB for WAL, and 36.22 MiB for spill. Cgroup memory reached the 512 MiB
limit with zero OOM events. A 9.86-second object-store pause left 94.76 MiB
in staging while all three signals continued to commit. The full staged
snapshot reached 262.26 MiB. Publication and expiration completed 34.51
seconds after capture, reclaiming 30,183 logs, 7,546 spans, and 11,592 points. The
log-only run with the same CPU and memory settings produced a 163 MiB snapshot.

An empty replacement volume used 262.26 MiB for the download and restored
to readiness in 0.90 s. It recovered 241,300 logs, 60,260 spans, and 92,264
metric points from the capture. All seven query probes succeeded after
restore, including the negative text search in 0.33 s. For compressed backups,
size staging for the full DuckDB copy and its compressed output together.
Size the restore volume for the unpacked database.
[Backup configuration](configuration.md#-daily-duckdb-backups)

## ⬆️ Upgrade to v3

**v3 starts with empty history.** Preserve the v2 volumes and backup prefix
if you need to recover pre-cutover data. Deleting them can permanently erase
logs, spans, metric points and events.

Stop v2 before starting v3. Use a fresh `/data` volume. With backups enabled,
use an empty `/staging` volume and a new, empty R2 prefix as well.
The migration numbers are unchanged, so starting v3 against an existing v2
file will skip the new log and span schema. There is no in-place upgrade.
Startup restore rejects v2 snapshots because their JSON columns do not match
the v3 schema. Keeping a v2 backup in R2 lets you recover it with v2.

Check readiness and confirm new exports appear in searches. With backups
enabled, verify the first backup in the new prefix.
To roll back, stop v3 and run v2 with its original volumes and prefix.
If the v2 database is unavailable, use v2 to [restore the latest completed
snapshot](#-restore-a-missing-duckdb-file) from the original prefix on a
fresh volume. That snapshot only covers data captured by that backup.
Records ingested by v3 stay on the v3 volumes and in the v3 backup history.

Go clients using the v3 bindings import
`github.com/alexfalkowski/einblick/v3/api/einblick/v1`. The `einblick.v1`
protobuf package and RPC methods are unchanged.

## ⬆️ Upgrade to v2

**Wiping v1 storage deletes pre-cutover logs.** The v2 cutover uses empty
`/data` and `/staging` volumes and a fresh R2 backup prefix. Remove the
`archive` configuration. To enable `backup`, mount a separate quota-limited
`/staging` volume large enough for the full DuckDB copy and its compressed
output together. The new search window fills
from exports received after cutover.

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

Set `queries.concurrency` in the deployment configuration before upgrading.
Use `1` to keep the previous limit. Startup fails if the setting is missing,
zero or negative. [Local telemetry queries](configuration.md#-local-telemetry-queries)

Update the running deployment's logging configuration before upgrading the
Einblick binary. If logs already go to Einblick's loopback gRPC listener,
add `telemetry.logger.headers.log-origin` with the running service name.
If logging is disabled or uses a stdout format, configure the OTLP logger
with the loopback endpoint, gRPC protocol and matching header together.
The header keeps a diagnostic for a self-export from generating another
batch. Set `trace-origin` and `metrics-origin` when enabling span or metric
self-export. Use `env:SERVICE_NAME` as the header value when the deployment
sets that variable. [Self-telemetry configuration](configuration.md#-self-telemetry)
