# Accepted design for component composition

The [database packages](../../../internal/database) group the DuckDB
connection in `sql`, schema migrations in `migrate`, snapshot management in
`backup`, and shared query helpers in `query`.

Go callers in Einblick can construct the live DuckDB handle, migrator and
repositories directly. The server modules use the same entry points. The log
and trace repository constructors load their embedded SQL and compose the
decorators from `logging.go` in their respective storage packages.
The traces module composes the storage and gRPC modules. Trace storage
registers its own repository constructor.
The log repository uses `RepositoryParams` for named dependencies in direct
calls and in the server module's dependency injection.
Each controller package registers its constructor with go-signal. The Logs
and Traces controllers each hold their signal's repository and range limit.
Route registration receives the controller and binds the MVC views.
The site registers `root/layout/shared.tmpl` with the MVC layout so full pages
and fragments can use the same named templates from the embedded filesystem.

The migration module passes the DuckDB history querier and the tracer from
`NewTracer` to `NewMigrator`. `NewTracer` obtains its tracer from the current
global OpenTelemetry provider. The decorator traces startup migrations and
delegates snapshot validation to the underlying migrator. Direct callers use
the same constructors.

The backup module and direct callers use `NewRetention` to share log and span
expiration between the worker and publisher. Both use `Retention.Expire`.
`NewWorker` takes a `*Retention` and an optional `*Publisher`. It owns
scheduling and cancellation.
`NewSnapshotPublisher` takes the workspace, the stores shared with restore,
and retention. The [R2 adapter](../../../internal/storage/r2) provides
independent connections for publication and discovery.
`NewSnapshotRestore` takes the shared stores, DuckDB configuration,
filesystem and migrator. `NewRestore` and `NewPublisher` wrap the public `Run`
and `PublishDue` operations with [backup diagnostics](../../../internal/database/backup/logging.go).
Direct callers can capture, inspect and remove a staged snapshot through
`Workspace`. The worker closes the publisher's workspace as its run ends.

Health exposes one registration for checks and observers. The [server module](../../../internal/cmd/module.go)
orders the migration, worker, and listener hooks. The backup module runs restore
in `BeforeRegister`, and the DuckDB provider opens the live pool during graph
construction. DuckDB pings the pool in `OnStart` before migrations. See
[startup restore](backups.md#startup-restore-for-duckdb-snapshots).
