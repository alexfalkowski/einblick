# 🧪 Development

[← Back to README](../README.md)

## 🏁 Setup

Follow the [quickstart](../README.md#-quickstart). Use the Go version in
[go.mod](../go.mod) and Ruby with Bundler. Building DuckDB support requires CGO
and a C/C++ compiler.

The Ruby test client also needs native DuckDB headers and a shared library
compatible with the gem pinned in [test/Gemfile.lock](../test/Gemfile.lock).
On macOS, install DuckDB through Homebrew:

```sh
brew install duckdb
```

The gem detects Homebrew without extra build flags. The configured
[CI image](../.circleci/config.yml) already supplies the native dependency.

## 🧱 Local dependencies

From the Einblick repository root, run `make start` when you need the shared
Floci emulator for R2 scenarios or test profiles that export traces to the
OpenTelemetry collector. The quickstart exports traces and metrics to
Einblick's own gRPC listener. Run `make stop` when you are done using the stack.
[Shared local dependencies](https://github.com/alexfalkowski/docker#-local-dependencies)

## 🥒 Tests and checks

Run commands from the repository root. The Cucumber/Nonnative harness starts
the server with [test/.config/server.yaml](../test/.config/server.yaml).
Choose the feature group you are changing.

```sh
make features-storage
make features-backup
make features-queries
make features-site
make features-service
```

`make features-backup` uses Floci from the shared stack on port `4566` and a
test relay on `4567`. Set `EINBLICK_FLOCI_PORT` if the emulator listens on a
different port. The tests create and remove a disposable bucket. The
[backup executor](../.circleci/config.yml) pins the CI image.

CircleCI runs the backup scenarios in four parallel Floci jobs. Use their
Make targets to run one group locally.

| Make target | Scenarios |
| --- | --- |
| `make features-backup-publication` | Snapshot publication, scheduling, and availability |
| `make features-backup-restore` | Startup restore on a disposable replacement data directory (`@backup_restore`) |
| `make features-backup-staging` | Staging and staged retries (`@backup_staging`) |
| `make features-backup-verification` | Verification failures and object changes (`@backup_verification`) |

Put new scenarios in at most one of `@storage`, `@backup`, `@queries`, and
`@site`. Give backup scenarios at most one of `@backup_restore`,
`@backup_staging`, and `@backup_verification`. The publication group covers the
other backup scenarios. The service group covers scenarios outside the four
main tags.
`make features` runs every scenario.
Use `make features feature=features/metrics/transport/grpc` or `make features feature=features/migrate`
to narrow a local run. Run groups one at a time locally because they share ports
and the test database. Run `make coverage` to merge the profiles in `test/reports/`
and write `coverage.html` in that directory.

In [CircleCI](../.circleci/config.yml) the groups run in separate jobs. Each job
stores its test reports and passes its raw Go coverage profiles to the coverage
job. The coverage job merges the profiles for a single Codecov upload.

Shared actions live in `test/lib`; [fixtures](../test/fixtures/README.md) provide
synthetic OTLP payloads. Storage scenarios stop the server before inspecting its
database. Some scenarios reset that database, so use only the disposable test
configuration. Logs and reports go to `test/reports/`.

Use `make lint` for Go, Ruby and protobuf checks and `make help` for other commands.
After documentation edits, run:

```sh
python3 tools/check_handoff.py
```

## 🪵 Logging

Use `Diagnose` for ingestion and query diagnostics. It writes to stdout only,
so request IDs remain available in pod logs, request metadata stays out of
retained telemetry, and an export cannot generate another export through its
own diagnostic.

Use `Report` for service outcomes that operators should be able to find in
their log destination, such as backup verification, restore and expiration.
It writes to stdout and sends a best-effort copy when OTLP logging is configured.
Include fields suitable for retention.
[Self-telemetry configuration](configuration.md#-self-telemetry)

DuckDB spans include SQL text for traced statements. Driver errors set the span
status to `ERROR` and include the exception message and `error.type`. SQL text
can include local paths, and exception messages can include bound telemetry
values.

## 🦆 Storage

For direct Go composition, finish any startup restore before calling
`sql.Open` from [the database SQL package](../internal/database/sql). It opens
the pool and registers a startup ping and cleanup with the supplied lifecycle.
Create the history querier with `migrate.NewQuerier`,
then construct the migrator with `migrate.NewMigrator(querier, migrate.NewTracer())`.
If you configure a custom tracer provider, install it before calling
`migrate.NewTracer()` or pass a tracer from that provider to `NewMigrator`.
After the startup ping succeeds, run `Migrate` before using the log repository.

Pass the application logger to the log, trace and metric `storage.NewRepository`
constructors. Each loads its embedded SQL once and composes its diagnostics.
Add SQL files under the owning storage package’s `queries/` directory and refer
to them by their package-relative paths. See [logging](#-logging) for the
delivery rules.

```mermaid
flowchart TD
    accTitle: Log query paths
    accDescr: The Logs page and versioned API use List for pages. Search and Auto-refresh use ListWithActivity to get rows and chart data from one snapshot. Initial chart loads and retries use Activity.
    Browser[Browser] -->|GET or PUT /logs| MVC[Logs MVC controller]
    Browser -->|GET /logs/activity| Chart[Activity MVC controller]
    Client[API client] -->|gRPC or HTTP RPC| API[Versioned ListLogs adapter]
    MVC -->|Page entry or pagination| List[Repository.List]
    MVC -->|Search or Auto-refresh| Refresh[Repository.ListWithActivity]
    API --> List
    Chart --> Activity[Repository.Activity]
    List --> DB[(DuckDB local rows)]
    Refresh --> DB
    Activity --> DB
```

The [typed API adapter](../internal/api/v1/logs/list.go) converts request and
response messages. The [MVC controller](../internal/site/logs/controller/controller.go)
handles form inputs and renders the page or fragment. Queries share one local
query slot with trace search and lookup. A synchronized Logs refresh reads the page and activity in one
transaction under a single query deadline. Waiting searches can cancel.
Log ingestion writes through `Repository.Add` independently of query admission.
See [pagination](queries.md#-results-and-pagination) for cursor behavior.

Keep timestamps as unsigned nanoseconds. Writes bind decimal strings to
`UBIGINT` to preserve the full unsigned range; conversions through floating-point
values or lower-precision timestamp types can lose data.

The [backup package](../internal/database/backup) owns snapshot staging,
scheduling, publication and startup restore. The [server module](../internal/cmd/module.go)
registers restore before the live DuckDB connector opens. Migrations finish
before the publication worker and listeners start. For direct composition, use
the same backup configuration for `backup.NewStores` and `backup.NewWorkspace`.
Share the stores with snapshot restore and publication. Run startup restore
before opening the live database. A nil restore means backups are disabled.

```go
recovery := backup.NewSnapshotRestore(stores, dbConfig, fs, migrator)
restore := backup.NewRestore(recovery, logger)
if restore != nil {
	if _, err := restore.Run(ctx); err != nil {
		return err
	}
}
```

```go
r := backup.NewRetention(logs, traces, metrics, queries)
workspace := backup.NewWorkspace(backupConfig, db, fs)
snapshots := backup.NewSnapshotPublisher(workspace, stores, r)
publisher := backup.NewPublisher(snapshots, logger, backup.NewTracer())
worker := backup.NewWorker(r, publisher)
```

For local expiration alone, use `backup.NewWorker(r, nil)`. Start the worker
after migrations and stop it before closing DuckDB. For one publication pass,
call `publisher.PublishDue(ctx)` directly and then `publisher.Close()`.
`PublishDue` returns the last known verified capture time and the publication
error. The capture time can still be available when an attempt fails. A zero
time means the publisher has no known verified capture. The
[DuckDB copy operation](../internal/database/sql/copy.go) creates a consistent
database file. The [R2 adapter](../internal/storage/r2) owns conditional S3 writes,
object discovery and streamed verification.

## 🔌 Query API

The [protobuf contract](../api/einblick/v1/service.proto) defines the generated
gRPC and HTTP RPC request/response messages. `internal/api/v1` composes the
query operation and its `NewServer`/`Register` transport adapters. HTTP uses
`POST /einblick.v1.Service/ListLogs`; select `application/pbjson` for canonical
protobuf JSON with RFC 3339 Timestamp values. See [query usage](queries.md).

The metric API uses the metric repository's `List` and `Query` operations.
The repository uses the shared query admission and UTC activity bucket
boundaries. DuckDB selects one page of series for the requested instrument and
the retained predecessor per stream. Metric calculations consume these ordered
observations and produce bounded time buckets. Each point references its metric descriptor, which belongs to a scope and resource.
The original OTLP headers are stored once per group when its first new point commits.

The metric series key groups successive points from the same resource,
instrumentation scope, instrument and set of point attributes. For example,
two instances exporting the same counter have separate keys, so their
cumulative values are subtracted within each instance before combining rates.
The database stores the key in `metric_points.stream_identity`. Point
timestamps distinguish samples within that series.

After changing the contract, regenerate the Go and Ruby clients and run the
protobuf checks.

```sh
make proto-format
make proto-generate
make proto-lint
make proto-breaking
```

`make proto-breaking` checks compatibility against `master`. Run it manually
while this branch renumbers the pre-release query fields. Re-enable the
CircleCI step when the renumbering merges into `master`.
Buf downloads the dependencies pinned in [api/buf.lock](../api/buf.lock) and
uses the remote plugins in [api/buf.gen.yaml](../api/buf.gen.yaml). Update the
OTLP schema dependency together with the Go and Ruby OTLP messages. Generated
files are checked in; edit the proto source and regenerate them.

## 🖥️ Logs site

The shared MVC server renders the embedded templates in
[`internal/site`](../internal/site). `GET /logs` returns a full document, and
Search and Auto-refresh use `PUT /logs` to return rows and the chart in one
fragment. Pagination uses the same route with a continuation token and returns
rows only. `GET /logs/activity` supplies the chart on the initial page and on
chart retry. The [Logs route package](../internal/site/logs/route) wires these
requests to the controllers. Change the [Logs views](../internal/site/logs/view)
for page-specific markup and `root/layout` for the shared layouts.
`GET /traces` renders the initial trace rows. `GET /traces/activity` supplies
the chart fragment, and first-page `PUT /traces` results include the chart.
Both activity routes use the [shared activity view](../internal/site/activity/view/activity.tmpl).
Keep user-facing strings in each [locale catalog](../internal/site/locales).
The [full-page layout](../internal/site/root/layout/full.tmpl) pins htmx and the
daisyUI component stylesheets from jsDelivr with Subresource Integrity,
following Web. Use the shared daisyUI controls with the Einblick theme.

Logs and Traces load the same site stylesheet and script. Both pages can open
the trace drawer and waterfall. Put theme and query layout styles under
`internal/site/assets/styles`. Keep component sources with their owning view
and add them to the site manifests in CSS cascade or JavaScript execution order.
A regular Go build embeds the sources. At startup, MVC assembles each bundle in
manifest order and generates its URL from the served bytes. The site returns
`404` with `Cache-Control: no-store` for outdated fingerprints.
[Logs assets](../internal/site/logs/assets) ·
[Traces assets](../internal/site/traces/assets) ·
[CSS manifest](../internal/site/assets/site.css.tmpl) ·
[JavaScript manifest](../internal/site/assets/site.js.tmpl)

Templates send exact RFC 3339 timestamps and UTC fallback text. The site script
formats user-facing times after initial render and fragment updates. It converts
Custom picker values to UTC when collecting form data. The repository and
shareable URLs continue to use absolute bounds.

## 🪿 Schema migrations

Goose discovers the numbered [application migrations](../internal/database/migrate/migrations)
through `embed.FS` and applies pending migrations before the listeners start.
[`dialect.go`](../internal/database/migrate/dialect.go) embeds the
[DuckDB history queries](../internal/database/migrate/queries).
`migrate.NewQuerier` checks that all six required history queries are present during
construction.

Preserve released migrations, including the initial log schema. Add a new
numbered SQL file for each schema change and extend the
[migration scenarios](../test/features/migrate). Each migration and its
history entry commit together. Document the supported rollback procedure in
the [recovery guidance](operations.md#-log-storage-and-recovery).

## 📦 Container builds

With Docker available, build for the required platform:

```sh
make build-docker platform=arm64
```

Use `platform=amd64` for that target. Keep `static=0` in the [Makefile](../Makefile):
DuckDB needs CGO and a compatible C/C++ runtime in the container.

## 📚 Product and design

The [requirements](requirements.md) define product behavior, and the
[implementation plan](review-and-plan.md) contains the remaining work.
The [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
guides changes to the browser workflows.
