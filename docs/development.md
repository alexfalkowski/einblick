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

CircleCI runs named feature groups in parallel. Use the same Make targets to
rerun a group locally, for example `make features-storage-migrations`,
`make features-queries-logs`, or `make features-site-metrics`. Find the other
targets with `make help`. The four backup groups use Floci.
The [backup test configuration](../test/.config/backup.yaml) uses a short retry
delay so staging scenarios can exercise consecutive passes in one service run.

| Make target | Scenarios |
| --- | --- |
| `make features-backup-publication` | Snapshot publication, scheduling, and availability |
| `make features-backup-restore` | Startup restore on a disposable replacement data directory (`@backup_restore`) |
| `make features-backup-staging` | Staging and staged retries (`@backup_staging`) |
| `make features-backup-verification` | Verification failures and object changes (`@backup_verification`) |

Put new scenarios in at most one of `@storage`, `@backup`, `@queries`, and
`@site`. Within storage, queries, or site, use at most one more specific tag.
Use `@metrics` or `@traces` for the corresponding signal and `@migration` for
storage schema tests. Scenarios without a more specific tag run with logs in
those three areas.
Give backup scenarios at most one of `@backup_restore`,
`@backup_staging`, and `@backup_verification`. The publication group covers the
other backup scenarios. The service group covers scenarios outside the four
main tags.
`make features` runs every scenario.
Use `make features feature=features/metrics/transport/grpc` or `make features feature=features/migrate`
to narrow a local run. Run groups one at a time locally because they share ports
and the test database. Run `make coverage` to merge the profiles in `test/reports/`
and write `coverage.html` in that directory.

Each feature job stores its test reports and passes its raw Go coverage profiles
to the coverage job, which merges them for a single Codecov upload.
[CircleCI configuration](../.circleci/config.yml)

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

Load embedded SQL from the owning storage package’s `queries/` directory.
Keep nanosecond timestamps exact. Writes bind decimal strings to `UBIGINT`
so the full unsigned OTLP range survives the trip through the driver.
Each signal repository loads its SQL once and composes its logging decorator.

Log Search and Auto-refresh call `ListWithActivity` to read the page and
chart from one DuckDB snapshot. Initial pages and pagination call `List`.
The initial chart and retries call `Activity`. All three signals share
one query slot, including queue waits in their deadline. Ingestion writes
enter through the signal repository independently of query admission.
[Log query implementation](../internal/logs/storage/list.go) ·
[Pagination behavior](queries.md#-results-and-pagination)

Restore runs before the live DuckDB connector opens. The startup ping and
schema migrations finish before the backup worker or listeners start. Stop
the worker before closing DuckDB. DuckDB owns the consistent copy, the backup
package owns staging and scheduling, and the R2 adapter owns object transfers
and verification. [Server lifecycle](../internal/cmd/module.go) ·
[Composition details](agents/accepted-design/composition.md)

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

`make proto-breaking` checks compatibility against `master`. CircleCI runs it
with the other protobuf checks.
Buf downloads the dependencies pinned in [api/buf.lock](../api/buf.lock) and
uses the remote plugins in [api/buf.gen.yaml](../api/buf.gen.yaml). Update the
OTLP schema dependency together with the Go and Ruby OTLP messages. Generated
files are checked in; edit the proto source and regenerate them.

## 🖥️ Browser site

The [site package](../internal/site) embeds the go-service MVC templates.
`GET /metrics`, `GET /logs` and `GET /traces` render full pages. Their PUT
routes return results fragments. Logs and Traces include activity in a new
search and keep the current chart when paging. `GET /logs/activity` and
`GET /traces/activity` load initial charts or retry them. [Shared activity view](../internal/site/activity/view/activity.tmpl)

Put common layout and controls in [root/layout](../internal/site/root/layout)
and user-facing strings in all [locale catalogs](../internal/site/locales).
Templates emit exact RFC 3339 timestamps and UTC fallback text. The browser
formats them after a render and converts Custom inputs back to absolute
timestamps for queries and shared links.

Keep component CSS and scripts beside the owning view. Register them in the
site manifests in cascade or execution order. At startup MVC assembles the
embedded sources and fingerprints the served bytes. An old fingerprint
returns `404` with `Cache-Control: no-store`. The full-page layout loads
pinned htmx, daisyUI and the Lucide icon font stylesheet from jsDelivr with
Subresource Integrity. Metrics loads uPlot the same way. [CSS manifest](../internal/site/assets/site.css.tmpl) ·
[JavaScript manifest](../internal/site/assets/site.js.tmpl)

## 🪿 Schema migrations

Goose discovers the numbered [application migrations](../internal/database/migrate/migrations)
through `embed.FS` and applies pending migrations before the listeners start.
[`dialect.go`](../internal/database/migrate/dialect.go) embeds the
[DuckDB history queries](../internal/database/migrate/queries).
`migrate.NewQuerier` checks that all six required history queries are present during
construction.

Preserve applied migrations from released schemas and add new numbered SQL
files for later changes. Before the first release of a schema, refine its
bootstrap migrations directly. Extend the [migration scenarios](../test/features/migrate). Each migration and its
history entry commit together. Document the supported rollback procedure in
the [recovery guidance](operations.md#-local-storage-and-recovery).

## 📦 Container builds

With Docker available, build for the required platform:

```sh
make build-docker platform=arm64
```

Use `platform=amd64` for that target. Keep `static=0` in the [Makefile](../Makefile):
DuckDB needs CGO and a compatible C/C++ runtime in the container.

## 📚 Product and design

The [requirements](requirements.md) define product behavior and acceptance.
The [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
guides changes to the browser workflows. Record owner-approved decisions in
[accepted design](agents/accepted-design.md).
