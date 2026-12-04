![Gopher](assets/gopher.png)
[![CircleCI](https://circleci.com/gh/alexfalkowski/einblick.svg?style=svg)](https://circleci.com/gh/alexfalkowski/einblick)
[![codecov](https://codecov.io/gh/alexfalkowski/einblick/graph/badge.svg)](https://codecov.io/gh/alexfalkowski/einblick)
[![Go Reference](https://pkg.go.dev/badge/github.com/alexfalkowski/einblick/v2.svg)](https://pkg.go.dev/github.com/alexfalkowski/einblick/v2)
[![Stability: Active](https://masterminds.github.io/stability/active.svg)](https://masterminds.github.io/stability/active.html)

# 🔭 Einblick

Einblick is an OpenTelemetry service for applications built on go-service.
It receives logs, metrics and traces over gRPC and commits accepted telemetry
to local DuckDB before acknowledgement.

## 🚀 Quickstart

Use Go, Ruby with Bundler, Make, a C/C++ compiler and native DuckDB
headers/library. macOS development uses Homebrew DuckDB; the configured CI image
includes the native dependency. See [development](docs/development.md) for details.
Run these commands from the repository root:

```sh
git submodule sync
git submodule update --init
make dep
make build
(cd test && ../einblick server -config file:.config/server.yaml)
```

In another terminal, check readiness:

```sh
curl --fail http://localhost:11000/einblick/readyz
```

The development configuration listens on HTTP port `11000` and gRPC port `12000`.
Its local database is `test/reports/recent.duckdb`. This development location is
disposable. Use a persistent mount to retain accepted telemetry.

## 📥 Telemetry ingestion

```mermaid
flowchart LR
    accTitle: Telemetry in Einblick today
    accDescr: Einblick acknowledges accepted telemetry after a DuckDB commit. The browser and API query logs and traces. Einblick optionally backs up DuckDB to R2 and restores a missing database at startup.
    OTLP["OTLP/gRPC exports"] -->|Commit before acknowledgement| DB[(DuckDB)]
    DB -->|Optional daily backups| R2[(Cloudflare R2)]
    R2 -->|Restore missing database at startup| DB
    Queries[Logs and Traces pages and query API] -->|Query logs and traces| DB
```

See [telemetry ingestion](docs/ingestion.md) for OTLP/gRPC methods, gzip,
responses and local examples. See [daily backups](docs/configuration.md#-daily-duckdb-backups) to configure R2 snapshots.

## 🔎 Telemetry queries

Open `http://localhost:11000/logs` to investigate acknowledged logs with
service, severity, string-body text and trace-ID filters. The Logs page
uses your browser language preferences and displays expandable typed log
details. Displayed times and the Custom range picker use your browser's time
zone. Open `http://localhost:11000/traces` to search by service, operation,
span duration and status, or open a trace ID across services. Both views read a
rolling seven-day window from local DuckDB. Discover and query the metrics
emitted by your services through gRPC or HTTP RPC. Open
`http://localhost:11000/metrics` for the catalog's HTTP, gRPC and per-instance
runtime charts. [Telemetry queries](docs/queries.md)

## ⚙️ Configuration

See [configuration](docs/configuration.md) for the development settings,
telemetry exporters, request limits and timeouts.

## 🛠️ Operations

See [operations](docs/operations.md) for health endpoints, persistent storage,
deployment and log recovery. Follow the [v2 upgrade steps](docs/operations.md#-upgrade-to-v2)
if you are upgrading an existing installation.

## 🧪 Development

See [development](docs/development.md) for the Cucumber harness, test output and
validation. Go API documentation is available on
[pkg.go.dev](https://pkg.go.dev/github.com/alexfalkowski/einblick/v2), and release
history is available in [GitHub releases](https://github.com/alexfalkowski/einblick/releases).

## 🧭 Roadmap

Linked investigation across Metrics, Logs, and Traces is planned.
See the [product requirements](docs/requirements.md) and
[implementation plan](docs/review-and-plan.md).
