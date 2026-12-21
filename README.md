![Gopher](assets/gopher.png)
[![CircleCI](https://circleci.com/gh/alexfalkowski/einblick.svg?style=svg)](https://circleci.com/gh/alexfalkowski/einblick)
[![codecov](https://codecov.io/gh/alexfalkowski/einblick/graph/badge.svg)](https://codecov.io/gh/alexfalkowski/einblick)
[![Go Reference](https://pkg.go.dev/badge/github.com/alexfalkowski/einblick/v3.svg)](https://pkg.go.dev/github.com/alexfalkowski/einblick/v3)
[![Stability: Active](https://masterminds.github.io/stability/active.svg)](https://masterminds.github.io/stability/active.html)

# 🔭 Einblick

Einblick collects OpenTelemetry logs, metrics and traces from go-service
applications and signed CloudEvents, including confirmed deployments from
Infraops. It commits accepted records to local DuckDB before acknowledging
them. Investigate telemetry and events in the browser or query telemetry
through the API.
Optional daily backups to Cloudflare R2 can restore a missing database.

## 🚀 Quickstart

Install Go matching [go.mod](go.mod), Ruby with Bundler, GNU Make, a C/C++
compiler and Air (`air` on your `PATH`). The test harness also needs native
DuckDB headers and libraries.
A fresh checkout needs GitHub SSH access for the `bin` submodule.
See [development setup](docs/development.md#-setup).

Run the following from the repository root.

```sh
git submodule sync
git submodule update --init
make dev
```

`make dev` installs dependencies, builds Einblick and runs it with the test
configuration. Air rebuilds and restarts the server when source files change.

Check readiness from another terminal.

```sh
curl --fail http://localhost:11000/einblick/readyz
```

The development receiver listens on gRPC port `12000`. Its database,
`test/reports/recent.duckdb`, is disposable. Use a persistent mount to retain
telemetry in an installation. [Configuration](docs/configuration.md)

## 🔎 Explore telemetry

Open the [Einblick home URL](http://localhost:11000/) to see Logs for the last
hour across all services.

| Page | What you can do |
| --- | --- |
| [Metrics](http://localhost:11000/metrics) | Read built-in request, Go runtime, filesystem and host charts. Select a chart interval and carry it into Logs or Traces. |
| [Logs](http://localhost:11000/logs) | Filter messages and inspect structured fields, timings and linked trace IDs. |
| [Traces](http://localhost:11000/traces) | Search sampled traces, inspect spans in a waterfall and find related logs. |
| [Events](http://localhost:11000/events) | Find events by source, type, subject or ID. Filter deployments by service and environment and open related telemetry. |

The example configuration collects Einblick’s own logs, metrics and traces. Choose
**einblick** in the service picker to see them. The local search window defaults
to seven days. [Browser and API queries](docs/queries.md)

## 📚 Documentation

- Configure OTLP clients and understand delivery and retries. [Ingestion](docs/ingestion.md)
- Set up storage, backups, the service catalog and self-telemetry. [Configuration](docs/configuration.md)
- Check health, recover data and upgrade an existing installation. [Operations](docs/operations.md) · [v3 cutover and data loss](docs/operations.md#-upgrade-to-v3)
- Build the service and run feature tests. [Development](docs/development.md)
- Check product scope and acceptance scenarios. [Requirements](docs/requirements.md)
