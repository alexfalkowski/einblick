# Accepted design for component composition

Follow the [shared Go conventions](../../../bin/skills/go-standards/references/conventions.md#user-facing-apis)
for direct construction, module registration and domain results.

The [database packages](../../../internal/database) group the DuckDB
connection in `sql`, schema migrations in `migrate`, snapshot management in
`backup`, and shared query helpers in `query`.
DuckDB owns the consistent database copy, `backup` owns snapshot identity,
staging and scheduling, and the [R2 adapter](../../../internal/storage/r2)
owns object transfers.

Direct callers and the server modules use `sql.Open`, `migrate.NewMigrator`
and each signal's `storage.NewRepository`. The log, metric and trace
repository constructors load their embedded SQL and compose the decorators
from `logging.go` in their respective storage packages.
The traces module composes the storage and gRPC modules. Trace storage
registers its own repository constructor.
The log repository uses `RepositoryParams` for named dependencies in direct
calls and in the server module's dependency injection.
Use the signal repositories as the entry points for storage operations. The
metric and trace repositories construct their private ingestion writers with
the live DuckDB handle and the loaded SQL. Each writer owns the transaction
for its export.
Each package that provides a go-signal constructor or registration keeps its
module in `module.go`. The Logs, Metrics and Traces controllers each hold their
signal's repository and range limit.
Each route package receives its controller and binds the MVC views.
The Metrics site turns service measurements into chart groups, labels and links.
Logs and Traces build their view models from query results. The site registers
`root/layout/shared.tmpl` with the MVC layout so full pages and fragments can
use the same named templates from the embedded filesystem.
[Browser layout and controls](log-queries.md#shared-browser-layout)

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
[Backup telemetry](../../../internal/database/backup/telemetry.go)
The workspace prepares staged files for upload. After the publisher verifies
the remote copy, the workspace passes the decompressed database path to
`Retention.Expire` and cleans up the temporary copy.
Direct callers can capture, inspect and remove a staged snapshot through
`Workspace`. The worker closes the publisher's workspace as its run ends.

Health exposes one registration for checks and observers. The [server module](../../../internal/cmd/module.go)
orders the migration, worker, and listener hooks. The backup module runs restore
in `BeforeRegister`, and the DuckDB provider opens the live pool during graph
construction. DuckDB pings the pool in `OnStart` before migrations. See
[startup restore](backups.md#startup-restore-for-duckdb-snapshots).
