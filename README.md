![Gopher](assets/gopher.png)
[![CircleCI](https://circleci.com/gh/alexfalkowski/einblick.svg?style=svg)](https://circleci.com/gh/alexfalkowski/einblick)
[![codecov](https://codecov.io/gh/alexfalkowski/einblick/graph/badge.svg)](https://codecov.io/gh/alexfalkowski/einblick)
[![Go Reference](https://pkg.go.dev/badge/github.com/alexfalkowski/einblick/v2.svg)](https://pkg.go.dev/github.com/alexfalkowski/einblick/v2)
[![Stability: Active](https://masterminds.github.io/stability/active.svg)](https://masterminds.github.io/stability/active.html)

# 🔭 Einblick

Einblick is an OpenTelemetry service for applications built on go-service.
It receives logs, metrics and traces over gRPC. Logs commit to local DuckDB
before acknowledgement. Metrics and traces are printed and discarded.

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
disposable; use a persistent mount to retain accepted logs.

## 📥 Telemetry ingestion

```mermaid
flowchart LR
    accTitle: Telemetry in Einblick today
    accDescr: Einblick acknowledges log exports after a DuckDB commit. The browser and API query local DuckDB. With backups enabled, Einblick publishes verified snapshots to R2 and restores a missing database at startup. Metrics and traces print to the service logger.
    OTLP["OTLP/gRPC exports"] -->|Logs commit before acknowledgement| DB[(DuckDB)]
    OTLP -->|Metrics and traces are printed| Logger[Service logger]
    DB -->|Optional daily backups| R2[(Cloudflare R2)]
    R2 -->|Restore missing database at startup| DB
    Queries[Logs page and ListLogs API] -->|Query logs| DB
```

See [telemetry ingestion](docs/ingestion.md) for OTLP/gRPC methods, gzip,
responses and local examples. See [daily backups](docs/configuration.md#-daily-duckdb-backups) to configure R2 snapshots.

## 🔎 Log queries

Open `http://localhost:11000/logs` to investigate acknowledged logs with
service, severity, string-body text and trace-ID filters. The Logs page
uses your browser language preferences and displays expandable typed log
details. Displayed times and the Custom range picker use your browser's time
zone. Searches read a rolling seven-day window from local DuckDB. See
[log queries](docs/queries.md) for the browser and API usage.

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

Persistence, queries and views for metrics and traces are planned.
See the [product requirements](docs/requirements.md) and
[implementation plan](docs/review-and-plan.md).
