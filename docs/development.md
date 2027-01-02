# 🧪 Development

[← Back to README](../README.md)

## 🏁 Setup

Follow the [quickstart](../README.md#-quickstart). Use the Go version in [go.mod](../go.mod) and Ruby with Bundler. Building DuckDB support requires CGO and a C/C++ compiler.

The Ruby test client also needs native DuckDB headers and a shared library compatible with the gem pinned in [test/Gemfile.lock](../test/Gemfile.lock). On macOS, install DuckDB through Homebrew:

```sh
brew install duckdb
```

The gem detects Homebrew without extra build flags. The configured [CI image](../.circleci/config.yml) already supplies the native dependency.

## 🧱 Local dependencies

For R2 scenarios, run `make start` from the Einblick repository root to start the shared Floci emulator. Run `make stop` when you are done with the [shared stack](https://github.com/alexfalkowski/docker#-local-dependencies).

For faster feature runs, keep an OpenTelemetry collector listening on localhost for OTLP over gRPC on port 4317 and HTTP on port 4318. It accepts final exports while Einblick shuts down between scenarios. The quickstart and scenarios that inspect Einblick's own telemetry still use Einblick's gRPC listener.

If you do not have a collector running, start one in another terminal from the repository root. This uses the [CircleCI configuration](../.circleci/config.yml) to discard the received telemetry. Stop it with Ctrl-C.

```sh
OTEL_CONFIG=$(ruby -ryaml -e 'puts YAML.safe_load_file(".circleci/config.yml", aliases: true).dig("executors", "go-with-otel", "docker", 1, "environment", "OTEL_CONFIG")')
docker run --rm -p 127.0.0.1:4317:4317 -p 127.0.0.1:4318:4318 \
  -e OTEL_CONFIG="$OTEL_CONFIG" otel/opentelemetry-collector --config=env:OTEL_CONFIG
```

### Upgrade metric instrumentation

When upgrading go-service or OpenTelemetry, check the versioned `semconv` imports in the [dashboard profile](../internal/metrics/storage/profile.go). Updating the Go module alone leaves those imports on their existing versions. Compare the names, scopes and units with the instruments reported by `ListMetrics`, especially the SQL and Redis pool metrics. Redis uses older connection names and omits units for usage and timeouts. A change to any of these fields can exclude previously stored readings from the dashboard. Run `make features-site-metrics` to check the charts against the retained telemetry fixtures.

## 🥒 Tests and checks

Run commands from the repository root. The Cucumber/Nonnative harness starts the server with [test/.config/server.yaml](../test/.config/server.yaml). Choose the feature group you are changing.

```sh
make features-storage
make features-backup
make features-queries
make features-site
make features-service
```

`make features-backup` uses Floci from the shared stack on port `4566` and a test relay on `4567`. Set `EINBLICK_FLOCI_PORT` if the emulator listens on a different port. The tests create and remove a disposable bucket. The [backup executor](../.circleci/config.yml) pins the CI image.

CircleCI runs two site jobs in parallel with storage, queries, service and the five backup groups. To reproduce a site job locally, run `make features-site-logs-events` for Logs, Events and browser sessions or `make features-site-metrics-traces` for Metrics and Traces. Run groups one at a time locally because they share ports and the test database. Use `make features-site` for the entire site suite.

For a focused local run, use a narrower target such as `make features-storage-events`, `make features-storage-migrations`, `make features-queries-logs`, or `make features-site-metrics`. Find the other targets with `make help`. The five backup groups use Floci. The [backup test configuration](../test/.config/backup.yaml) uses a short retry delay so backup scenarios can exercise consecutive passes in one service run.

| Make target | Scenarios |
| --- | --- |
| `make features-backup-publication` | Snapshot publication and backup availability |
| `make features-backup-restore` | Startup restore on a disposable replacement data directory (`@backup_restore`) |
| `make features-backup-scheduling` | Follow-up captures, clock skew, and recovery-point reporting (`@backup_scheduling`) |
| `make features-backup-staging` | Staging failures, upload retries, and cleanup (`@backup_staging`) |
| `make features-backup-verification` | Verification failures and object changes (`@backup_verification`) |

Put new scenarios in at most one of `@storage`, `@backup`, `@queries`, and `@site`. Within storage, queries, or site, use at most one more specific tag for the focused local targets. Use `@metrics` or `@traces` for the corresponding signal, `@events` for HTTP deployment event storage and `@migration` for storage schema tests. Events browser scenarios also use `@events` and can be run with `make features feature=features/site/events.feature`. Scenarios without a more specific tag run with logs in those three areas. Give backup scenarios at most one of `@backup_restore`, `@backup_scheduling`, `@backup_staging`, and `@backup_verification`. The publication group covers the other backup scenarios. The service group covers scenarios outside the four main tags. Use the public OTLP and query APIs for shared storage guarantees, including reading acknowledged records after a restart. Apply `@duckdb` when setup or verification needs native SQL, a DuckDB file, or a DuckDB-specific diagnostic. `make features` runs every scenario. Use `make features feature=features/metrics/transport/grpc` or `make features feature=features/migrate` to narrow a local run. Run `make coverage` to merge the profiles in `test/reports/` and write `coverage.html` in that directory.

Each feature job stores its test reports and passes its raw Go coverage profiles to the coverage job, which merges them for a single Codecov upload. [CircleCI configuration](../.circleci/config.yml)

Shared actions live in `test/lib`; [fixtures](../test/fixtures/README.md) provide synthetic OTLP payloads. Storage scenarios stop the server before inspecting its database. Some scenarios reset that database, so use only the disposable test configuration. Logs and reports go to `test/reports/`.

Use `make lint` for Go, Ruby, protobuf and JavaScript checks. Install Oxlint locally to run `make js-lint` or `make js-fix-lint`. The [CI image](../.circleci/config.yml) supplies Oxlint.

### Try a storage backend

Replace `duckdb.Module` and its import in [`cmd.Module`](../internal/cmd/module.go) with the backend's module and rebuild. The module supplies the shared config and the log, metric, trace and deployment event repositories. Configure `hooks` in the test profile so the service can start. The module calls `health.Register` with its database check. Register any storage hooks that must run before the listeners start in the backend's own `signal.Register` callback. Repository constructors run when a consumer first requests them. Give the executable disposable storage and the HTTP and gRPC listeners from the [default test profile](../test/nonnative.yml), so the OTLP fixtures, public query clients and browser scenarios can reach it.

For metric ingestion, use [`Metric.IsValid`](../internal/metrics/storage/metric.go) to check instrument metadata and [`otlp`](../internal/metrics/otlp/point.go) to validate numeric and histogram points. Keep the stored point identity and replay handling in the backend.

When implementing `ServiceMetrics`, use [`storage.ServiceProfile()`](../internal/metrics/storage/profile.go) for the dashboard's instrument names, scopes and matching rules. Translate the profile into the backend's query parameters when constructing the reader. The [DuckDB reader](../internal/storage/duckdb/metrics/internal/service/profile.go) shows how to preserve the distinction between an explicit monotonicity requirement and a pool instrument that accepts either value.

Use [`series`](../internal/metrics/series) to align the query window and calculate rates and percentiles. Supply each stream in chronological order, with a negative bucket index for a reading before the window that establishes a baseline. The dashboard shares calculations for [requests](../internal/metrics/request), [connection pools](../internal/metrics/pool) and [runtime, host and filesystem readings](../internal/metrics/service). The backend groups readings by reporter, matches pool counters from the same collection and identifies periods of unchanged filesystem capacity.

Copy the Nonnative test profile and set its server command and `-config file:<path>` argument. Keep `SERVICE_NAME: einblick` in the server environment so the readiness probes work with a renamed executable. Use the `go` section for an instrumented Go test binary or a `command` argv array for a regular executable. Relative paths resolve from `test/`. Use the directory of the selected service config for the query-timeout and query-range profiles used by restart scenarios. Keep the backend settings in each profile and match the query settings in the [DuckDB test configs](../test/.config).

Browser scenarios sign in as `viewer` after each restart. Copy `transport.http.session` and `transport.access` from the [test server configuration](../test/.config/server.yaml) into the main, query-timeout and query-range profiles. These settings provide the test account, session store and [route grants](../test/fixtures/access_policy.csv).

Run the shared scenarios against the prebuilt executable from the repo root.

```sh
EINBLICK_TEST_PROFILE=/path/to/nonnative.yml make -C test features tags='not @duckdb'
```

The `@duckdb` scenarios use native fixtures for fault injection, file inspection, migrations, and snapshot recovery. The regular DuckDB feature targets include them as before. If you are setting up Ruby solely for shared scenarios, you can exclude DuckDB's test gems with `BUNDLE_WITHOUT=duckdb`.

## 🪵 Logging

Use `Summarize` in the DuckDB logging decorators for successful exports and queries. Pass the request context so go-service includes the fields in its sampled summary. Use `query_duration` for storage timing because `duration` measures the whole request. Without an active operation, `Summarize` writes a standalone diagnostic.

Use `Log` for errors and operational events that must survive trace sampling. Einblick writes to stdout and OTLP. Marked self-export diagnostics stay on stdout. [Self-telemetry configuration](configuration.md#-self-telemetry)

DuckDB spans include SQL text for traced statements. Driver errors set the span status to `ERROR` and include the exception message and `error.type`. SQL text can include local paths. Exception messages in logs and spans can include bound telemetry values.

## 🦆 Storage

Load embedded SQL from each DuckDB repository's `queries/` directory. Keep nanosecond timestamps exact. Writes bind decimal strings to `UBIGINT` so the full unsigned OTLP range survives the trip through the driver. Each signal repository loads its SQL once and composes its logging decorator.

Full Logs, Traces and Events pages, in-page searches, and timed refreshes call `ListWithActivity` to read the page and chart from one DuckDB snapshot. In-page pagination calls `List` and keeps the chart already displayed. Browser and API queries share the `queries.concurrency` limit. Each query deadline includes the wait for a slot. Ingestion writes enter through the signal repository independently of query admission. [Log query implementation](../internal/storage/duckdb/logs/internal/search) · [Trace query implementation](../internal/storage/duckdb/traces/internal/search) · [Pagination behavior](queries.md#-results-and-pagination)

Restore runs before the live DuckDB connector opens. The startup ping and schema migrations finish before the backup worker or listeners start. Stop the worker before closing DuckDB. DuckDB owns the consistent copy, the backup package owns staging and scheduling, and the R2 adapter owns object transfers and verification. [DuckDB lifecycle](../internal/storage/duckdb/module.go) · [Composition details](agents/accepted-design/composition.md)

## 🔌 Query API

The [protobuf contract](../api/einblick/v1/service.proto) defines the generated gRPC and HTTP RPC request/response messages. `internal/api/v1` composes the query operation and its `NewServer`/`Register` transport adapters. HTTP uses `POST /einblick.v1.Service/ListLogs`; select `application/pbjson` for canonical protobuf JSON with RFC 3339 Timestamp values. See [query usage](queries.md).

The metric API uses the metric repository's `List` and `Query` operations. The repository uses the shared query admission and UTC activity bucket boundaries. DuckDB selects one page of series for the requested instrument and the retained predecessor per stream. Metric calculations consume these ordered observations and produce bounded time buckets. Each point references its metric descriptor, which belongs to a scope and resource. The original OTLP headers are stored once per group when its first new point commits.

The metric series key groups successive points from the same resource, instrumentation scope, instrument and set of point attributes. For example, two instances exporting the same counter have separate keys, so their cumulative values are subtracted within each instance before combining rates. The database stores the key in `metric_points.stream_identity`. Point timestamps distinguish samples within that series.

After changing the contract, regenerate the Go and Ruby clients and run the protobuf checks.

```sh
make proto-format
make proto-generate
make proto-lint
make proto-breaking
```

`make proto-breaking` checks compatibility against `master`. CircleCI runs it with the other protobuf checks. Buf downloads the dependencies pinned in [api/buf.lock](../api/buf.lock) and uses the remote plugins in [api/buf.gen.yaml](../api/buf.gen.yaml). Update the OTLP schema dependency together with the Go and Ruby OTLP messages. Generated files are checked in; edit the proto source and regenerate them.

## 🖥️ Browser site

The [site package](../internal/site) embeds the go-service MVC templates. `GET /metrics`, `GET /logs`, `GET /traces` and `GET /events` render the selected filters and results together. Search and Auto-refresh use PUT for in-page updates. Logs, Traces and Events include activity in a new search and keep the current chart when paging in place. `GET /logs/activity` and `GET /traces/activity` also serve standalone chart fragments. [Shared activity view](../internal/site/activity/view/activity.tmpl)

Put common layout and controls in [root/layout](../internal/site/root/layout) and user-facing strings in all [locale catalogs](../internal/site/locales). Templates emit exact RFC 3339 timestamps and UTC fallback text. The browser formats them after a render and converts Custom inputs back to absolute timestamps for queries and shared links.

Keep each view's setup module, styles and related scripts together in its `assets` directory. Group related shared assets by component, like [query controls](../internal/site/assets/query) and the [tooltip](../internal/site/assets/tooltip). The Traces entry point owns the trace drawer and initializes it wherever it is rendered, including on Logs. Each view finds its own markup and imports its own modules and shared components. Shared modules import other shared code.

The site entry point calls shared setup and the four view entry points and passes htmx and uPlot to the setups that use them. Use explicit relative imports and run `make js-lint` to check these import boundaries. [JavaScript entry point](../internal/site/assets/site.js)

Register styles in the CSS manifest in cascade order. At startup, go-service MVC assembles the CSS manifest, bundles the embedded JavaScript modules and fingerprints both assets. An old fingerprint returns `404` with `Cache-Control: no-store`. The full-page layout loads pinned htmx, daisyUI and the Lucide icon font stylesheet from jsDelivr with Subresource Integrity. Metrics loads uPlot the same way. [CSS manifest](../internal/site/assets/site.css.tmpl)

## 🪿 Schema migrations

Goose discovers the numbered [application migrations](../internal/storage/duckdb/migrate/migrations) through `embed.FS` and applies pending migrations before the listeners start. [`dialect.go`](../internal/storage/duckdb/migrate/dialect.go) embeds the [DuckDB history queries](../internal/storage/duckdb/migrate/queries). `migrate.NewQuerier` checks that all six required history queries are present during construction.

Preserve applied migrations from released schemas and add new numbered SQL files for later changes. Before the first release of a schema, refine its bootstrap migrations directly. Extend the [migration scenarios](../test/features/migrate). Each migration and its history entry commit together. Document the supported rollback procedure in the [recovery guidance](operations.md#-local-storage-and-recovery).

## 📦 Container builds

With Docker available, build for the required platform:

```sh
make build-docker platform=arm64
```

Use `platform=amd64` for that target. Keep `static=0` in the [Makefile](../Makefile): DuckDB needs CGO and a compatible C/C++ runtime in the container.

## 📚 Product and design

The [requirements](requirements.md) define product behavior and acceptance. Use the [working MVC site](../internal/site) with real telemetry as the visual reference for browser changes. Record owner-approved decisions in [accepted design](agents/accepted-design.md).

The [embedded storage engine proposal](storage-engine.md) compares DuckDB with experimental Go designs and describes how to evaluate storage libraries and custom implementations.
