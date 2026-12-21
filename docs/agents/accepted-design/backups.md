# Accepted design for backups

These entries are part of the [accepted design](../accepted-design.md).

## Daily DuckDB snapshots

Use local DuckDB for V1 searches over a rolling seven-day window. Store a
verified snapshot in R2 at least daily. Store capture and migration timestamps
in UTC. The backup transfer uses the existing go-service HTTPS endpoint
validation. A local emulator can use a numeric loopback HTTP endpoint.

Default to Zstandard streams to fit more recovery points in the R2 Standard
storage allowance. Use go-service's streaming codecs for Zstandard, S2, and
Snappy, selected by `backup.compressor` for new captures. Use the codec name
as the suffix after `.duckdb.`, including `.duckdb.zstd` for Zstandard.
Discover completed snapshots and resume staged files across these formats.
Decode each file according to its suffix. Hash the stored bytes for publication
and retry identity. The owner accepted retiring both the uncompressed
`.duckdb` format and the earlier Zstandard suffix `.duckdb.zst` for restore
and staged retries. With only those backups, a missing database initializes
empty until the first snapshot with a supported suffix is verified.
[Snapshot publication](../../operations.md#-duckdb-snapshot-publication)

Keep the daily capture schedule separate from failure recovery. Resume a staged
snapshot before allocating and uploading a fresh copy. Once the staged snapshot
verifies, schedule any overdue fresh capture in a later pass. The same
staged copy becoming eligible as the clock advances cannot satisfy that
capture. Use bounded backoff for failed publication passes.
Use `backup.retry_delay` for the first retry and the pause before an overdue
follow-up capture. The default is one minute, and the cap is 15 minutes.
[Snapshot publication](../../operations.md#-duckdb-snapshot-publication)

Use the R2 object key and its matching verification marker as the durable
record of a verified capture. When discovery is incomplete, report the capture
time and age if the current worker still has a last known verified recovery
point in memory. After a restart during an R2 outage, operators can consult
earlier verification logs while available. This avoids persisting duplicate
backup state on the live volume. Revisit this choice if an actual incident
shows operators need an independent recovery-age signal.

## Startup restore for DuckDB snapshots

The owner selected automatic restore when the local database file is missing.
Startup checks for the file before opening DuckDB. It opens an existing file
locally or restores the latest verified snapshot before serving traffic. A
new installation can initialize a database after R2 confirms there is no
completed snapshot. The restore logger reports that confirmation at INFO before
DuckDB opens the database. An R2 access error or failed restore keeps startup
unready.
Restore considers completed snapshots ahead of the replacement host's clock.
A dangling database symlink keeps startup unready and requires operator repair.

For E-13, the owner trusts R2 backup writers to supply databases safe for
Einblick to open and accepts the risk to service-readable files if that write
access is compromised. Restrict backup-prefix writes to Einblick and trusted
backup operators. [Backup configuration](../../configuration.md#-daily-duckdb-backups)

Keep one backup module. It restores the file in `BeforeRegister`. The DuckDB
module then opens the live pool when the server graph resolves it. Migrations
run during lifecycle startup. `backup.restore_timeout` sets a cooperative deadline
for the restore attempt. Blocked native DuckDB and filesystem calls can outlast
it. Existing backup configurations default to 15 seconds.

The owner selected a clean cutover with a fresh DuckDB database and an empty R2
backup prefix. Let the seven-day window fill from new ingestion. For later
intentional resets, select an empty backup prefix and let previous backups
follow their retention policy. [Recovery contract](../../requirements.md#9-durability-and-recovery-contract)

## v2 release

Ship the storage cutover as Einblick v2 with the `/v2` Go module path and the
`einblick.v1` protobuf namespace. Start with empty data and staging volumes and
an empty R2 backup prefix. Evaluate recovery from v2-created snapshots.
Defer cross-version backup compatibility work until the feature set is complete
and the storage schema has stabilized.
Current-schema restore and integrity checks still apply.
[Upgrade instructions](../../operations.md#-upgrade-to-v2)

## v3 storage cutover

Ship the DuckDB schema change as v3 with the `/v3` Go module path and the
`einblick.v1` protobuf namespace. The owner accepts starting with empty
history. Revise the [bootstrap migrations](../../development.md#-schema-migrations)
directly for v3 and skip an in-place upgrade from v2.

Store log timestamps, severity, trace and span IDs, and string bodies in
native DuckDB columns. A null message leaves the body in the binary Protobuf
payload, so an empty string stays distinct from a missing or typed body.
Keep the original attributes in the payload and project string values of
the `system` attribute for protocol searches. Reconstruct records for the
selected page. Keep resource and scope headers in Protobuf JSON.

Use DuckDB's native Zstandard compression for log messages, binary log and
[span payloads](telemetry.md#trace-ingestion), the JSON distributions of
[recorded histograms](telemetry.md#metric-ingestion), and JSON event data
and extensions. Let DuckDB choose the
encoding for repeated point attributes and sparse binary metric payloads.
Keep the R2 codec independent of the column encodings.

Start v3 with a fresh database. With backups enabled, use an empty workspace
and a new, empty R2 prefix to exclude v2 snapshots from restore and retries.
Only telemetry and events received after cutover appear in v3.
[Upgrade instructions](../../operations.md#-upgrade-to-v3)

## Backup staging volume

Keep the existing quota-limited `/staging` volume for snapshot publication
and `/data` for the live DuckDB file, WAL and spill. Use the dedicated staging
volume's access controls, including the pod's volume group, to limit access to
Einblick and trusted administrators. Stage a startup restore beside the live
file so it can be installed atomically.
The background worker validates publication staging and reports failures while
Einblick continues serving from a usable local database.
[Backup configuration](../../configuration.md#-daily-duckdb-backups)

## R2 backup retention

Infraops owns R2 lifecycle rules. Expiration uses snapshot object age and deletion
can be asynchronous. Local event-time retention has its own clock. Document and
verify the active rule when changing or removing it. [Retention requirements](../../requirements.md#85-retention-and-delivery-semantics)

Expire records by matching live rows against the verified staged snapshot.
When resuming a staged snapshot that is already marked, verify the marked
remote object's bytes before expiration. A failed read-back keeps staging and
live rows for retry. Rows committed after capture remain eligible for a later
backup. Expiration with backup disabled uses the local event-time cutoff alone.
[Snapshot publication](../../operations.md#-duckdb-snapshot-publication)

Log a failed local expiration per signal and let the next normal expiration
pass attempt to reclaim rows that are then eligible. After successful remote
verification, a per-signal DuckDB expiration failure leaves the verified
publication outcome and capture schedule in effect. The owner accepts delayed
space reclamation after an isolated failure. Revisit this if production shows
recurring failures or meaningful pressure on the live volume from delayed
expiration.

## Multipart upload cleanup

The owner accepts that the S3 client can continue a stalled multipart abort
after the worker is cancelled. The abort can consume the service's shutdown
budget. Apply the configured R2 HTTP retries to aborts for a known upload ID
within the existing abort deadline. The bucket lifecycle handles incomplete
uploads whose IDs were never returned. [Backup operations](../../operations.md#-duckdb-snapshot-publication)
