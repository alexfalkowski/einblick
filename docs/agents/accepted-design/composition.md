# Accepted design for component composition

Go callers in Einblick can construct the live DuckDB handle, migrator, log
repository and its logging decorator directly. The server modules use the
same entry points. Constructors load their own embedded SQL.

Backup exposes the shared stores, a callable restore operation and a worker
with callable `Start` and `Stop` methods. Backup diagnostics live in the
[backup telemetry package](../../../internal/backup/telemetry) and are composed
with restore and publication by the backup package. Both operations use the
concrete R2 store, with independent connections for publication and discovery.
Health exposes one registration for checks and observers. The [server module](../../../internal/cmd/module.go)
owns hook order. Restore precedes the live DuckDB open, and migrations precede
the worker and listeners. See [startup restore](backups.md#startup-restore-for-duckdb-snapshots).
