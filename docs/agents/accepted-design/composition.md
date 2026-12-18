# Accepted design for component composition

Follow the [shared Go conventions](../../../bin/skills/go-standards/references/conventions.md#user-facing-apis)
for direct construction, module registration and domain results.

[The server module](../../../internal/cmd/module.go) selects the storage backend
by including `duckdb.Module` before the listeners. The server consumes the
repository contracts defined in the logs, metrics, traces and events storage
packages. Their requests, results, and errors describe signal behavior.
The receiver registers `POST /events` only when go-service supplies a webhook.
The Events browser routes remain available independently. Shared query rules live in
[`storage/query`](../../../internal/storage/query).

The [DuckDB module](../../../internal/storage/duckdb) supplies the repositories,
typed configuration, database check, and lifecycle hooks. Its `sql` package
owns the connection and consistent database copy, `migrate` owns schema
migrations, `backup` owns snapshots, and the
[R2 adapter](../../../internal/storage/r2) owns object transfers.
Each signal constructor loads its embedded SQL once and wraps the DuckDB
`repository` in `loggingRepository`. Signal callers and backup retention share
that decorated instance. Only DuckDB retention sees the snapshot path.
Each signal package defines `RepositoryParams` for direct construction and
go-signal injection. Only log storage needs the OTLP encoding buffer pool.
Use the signal repositories as the entry points for storage operations. The
metric and trace repositories construct their private ingestion writers with
the live DuckDB handle and the loaded SQL. Each writer owns the transaction
for its export.
Each package that provides a go-signal constructor or registration keeps its
module in `module.go`. The Logs, Metrics and Traces controllers each hold their
signal's repository and range limit.
Each route package receives its controller and binds the MVC views.
Full-page query timeout handlers pass the controller's page model through
`mvc.Error[M]` so MVC renders the usual view with its selected filters and
empty results.
The Metrics site turns service measurements into chart groups, labels and links.
Logs and Traces build their view models from query results. The site registers
`root/layout/shared.tmpl` with the MVC layout so full pages and fragments can
use the same named templates from the embedded filesystem.
The site registers the go-service version in the shared MVC function map
before its routes parse the full-page layout.
[Browser layout and controls](log-queries.md#shared-browser-layout) ·
[Version module](../../../internal/site/version/module.go)

The migration module passes the DuckDB history querier from `NewQuerier` and
the tracer from `NewTracer` to `NewMigrator`. `NewTracer` obtains its tracer
from the current global OpenTelemetry provider. The decorator traces startup
migrations and delegates snapshot validation to the underlying migrator.
Direct callers use the same constructors.

The backup module and direct callers use `NewRetention` to share telemetry
expiration between the worker and publisher. Both use `Retention.Expire`.
`NewWorker` takes a `*Retention`, an optional `Publisher` and a `*Config`
for the retry delay. A nil config uses the default delay. The worker owns
scheduling and cancellation.
`NewPublisher` composes snapshot publication with a telemetry decorator and
returns the `Publisher` interface. The publisher takes the workspace, the
stores shared with restore, and retention. The R2 adapter provides independent
connections for publication and discovery. The publication outcome gives the
worker the next capture due time and gives the decorator the last verified
recovery point and any warning from preparing the staged copy for expiration.
The workspace and startup restore receive go-service's streaming codec
registry. The workspace selects the codec for new captures from backup
configuration. Restore and staged retention select the codec from the
snapshot filename. `NewRestorer` receives the registry, shared stores, DuckDB
configuration, filesystem, migrator and logger through `RestorerParams`.
It returns a `Restorer` with a decorator that logs the outcome of `Run`.
The publication decorator logs and traces `PublishDue`.
[Backup telemetry](../../../internal/storage/duckdb/backup/telemetry.go)
The workspace prepares staged files for upload. After the publisher verifies
the remote copy, the workspace passes the decompressed database path to
`Retention.Expire` and cleans up the temporary copy.
Direct callers can capture, inspect and remove a staged snapshot through
`Workspace`. The worker closes the publisher's workspace as its run ends.

The shared health registration uses the check supplied by the storage module.
The backup module runs restore in `BeforeRegister`, and the DuckDB provider
opens the live pool during graph construction. DuckDB pings the pool in
`OnStart` before migrations. The storage module registers migrations and
the backup worker before the server registers listener hooks. See
[startup restore](backups.md#startup-restore-for-duckdb-snapshots).
