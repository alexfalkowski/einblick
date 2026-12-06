# Accepted design for component composition

The [database packages](../../../internal/database) group the DuckDB
connection in `sql`, schema migrations in `migrate`, snapshot management in
`backup`, and shared query helpers in `query`.

Go callers in Einblick can construct the live DuckDB handle, migrator and
repositories directly. The server modules use the same entry points. The log, metric
and trace repository constructors load their embedded SQL and compose the
decorators from `logging.go` in their respective storage packages.
The traces module composes the storage and gRPC modules. Trace storage
registers its own repository constructor.
The log repository uses `RepositoryParams` for named dependencies in direct
calls and in the server module's dependency injection.
Use the signal repositories as the entry points for storage operations. The
metric and trace repositories construct their private ingestion writers with
the live DuckDB handle and the loaded SQL. Each writer owns the transaction
for its export.
Each package that provides a go-signal constructor or registration owns a
`module.go`. Feature modules compose those package modules. The Logs, Metrics
and Traces controllers each hold their signal's repository and range limit.
Each route package receives its controller and binds the MVC views.
Storage returns telemetry records, measurements and pagination metadata.
The Metrics site turns service measurements into chart groups, labels and
links. Logs and Traces build their own view models from query results.
The site registers `root/layout/shared.tmpl` with the MVC layout so full pages
and fragments can use the same named templates from the embedded filesystem.
Use the shared query heading and form for Metrics, Logs, and Traces. Each
view supplies its signal-specific fields and search route. The heading uses
the shared Auto-refresh control and the views share its browser timer.
Remember the Auto-refresh interval in browser-tab session storage so it
carries over between views and on reload. Default to Off before a choice is saved.
Use the browser's cross-document transition for full-page navigation when the
browser supports it and the user allows motion. Keep the shared header steady
while the page content crossfades. Reserve space for icons and Auto-refresh
while the browser loads their assets and initializes the controls.
Use Lucide outline icons in the navigation, headings and detail sections of
all three views. Keep the text labels and reuse the browser favicon beside
the Einblick wordmark. Load the pinned Lucide icon font stylesheet from
jsDelivr with Subresource Integrity. Full pages and refreshed results use
the same icon classes.
Use `KeepExactBounds` for the applied time selection across all three views.
The **Custom** picker produces links with exact start and end timestamps.
Use `window` for rolling links, and keep `search_window` on exact continuations
that need to remember a rolling preset.

The migration module passes the DuckDB history querier and the tracer from
`NewTracer` to `NewMigrator`. `NewTracer` obtains its tracer from the current
global OpenTelemetry provider. The decorator traces startup migrations and
delegates snapshot validation to the underlying migrator. Direct callers use
the same constructors.

The backup module and direct callers use `NewRetention` to share telemetry
expiration between the worker and publisher. Both use `Retention.Expire`.
`NewWorker` takes a `*Retention`, an optional `*Publisher` and a `*Config`
for the retry delay. A nil config uses the default delay. The worker owns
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
