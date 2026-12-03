# Implementation queue

[Requirements](requirements.md) own the V1 product contract and open decisions.
This file contains the remaining feature steps, prerequisites, and acceptance
evidence. [AGENTS.md](../AGENTS.md) owns the implementation workflow.

## Continue from here

Say `Continue docs/review-and-plan.md`. Each continuation handles one step.

**Current step:** E-21 — Add the service catalog and protocol-specific Overview.

**Status:** ready.

**Next action:** After owner review of E-20, add catalog validation and
protocol-specific Overview panels over the native metric queries.

### Resume context

- Use the [stored metric contract](ingestion.md#-metric-support-and-delivery)
  and [metric fixtures](../test/fixtures/README.md#-metrics) for query cases.
  A local probe configured the [pinned go-service](../go.mod) OTLP/gRPC reader
  to export once per second, requested `GET /logs` and read the resulting
  DuckDB rows. It confirmed `go.goroutine.count` as a non-monotonic sum and
  `go.memory.allocations` as a monotonic sum in the runtime scope. Both
  `http.server.request.duration` and `rpc.server.call.duration` were explicit
  histograms in seconds. The fixture's gauge is synthetic. Use the observed
  sum values for the goroutine chart and the allocation sum for rates. Distinct
  overlapping intervals remain available for query-time handling.
- Use the [combined workload sizing](operations.md#-combined-workload-sizing)
  when validating Overview against the shared query budget. The
  [native metric query API](queries.md#-query-metric-series-through-the-api)
  returns coverage and typed series context for panel rendering.
- Use the existing MVC service, embedded locales, shared layouts and theme for
  E-21 and E-22. Keep the
  [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
  and test direct fixed-range links, relative reloads, in-place paging and
  localized partial-page timeout feedback.
- Keep [response byte budgeting and admission through response completion](agents/accepted-design/log-queries.md#response-work-after-repository-admission)
  deferred.

## 1. Remaining steps

| Unit | Phase / entry | Remaining deliverable | Evidence to close |
| --- | --- | --- | --- |
| E-21 | P10; E-20 reviewed | Add catalog validation and protocol-specific Overview panels over verified metric queries. | AC-023/AC-024/AC-027: HTTP-only, gRPC-only, dual and worker entries, uncatalogued telemetry, units, aggregation, bounded charts and no-data states. |
| E-22 | P10; E-21 reviewed | Complete linked investigation in the multilingual MVC site and the operator docs. | Full AC-013/AC-015/AC-016/AC-022/AC-025/AC-027 and remaining frontend AC-023/AC-024. |

## 2. Shared implementation and validation

- Reuse CGO, protected persistent storage, the shared release tooling, and the
  current R2 client and disposable Floci harness. Use the owning repository
  workflow and compare the consumed sibling and go-service revisions before
  implementation. [Existing integration surfaces](requirements.md#6-existing-integration-surfaces)
- Keep migration and restore lifecycle ordering explicit. Validate
  current-schema backup reopening, unsupported schema handling, exclusive writing
  and shutdown with backup work active. At feature completion, check how restore
  handles migration conflicts in snapshots from earlier development versions.
  The owner handles deployment and cutover.
- The live query path and OTLP acknowledgements depend on the local database.
  During backup and retention, test first page, negative text search, chart
  count, ingestion latency, WAL, spill, and disk high-water use. Size upload
  and R2 retention from complete measured snapshot bytes and request counts.
  Recheck the combined workload as traces and metrics are added.
- Extend the existing fixtures with actual resource, scope and instance identity
  and instrumentation versions. Label synthetic cases. Check commit failure,
  supported content, receipt/event time and signal-specific duplicate handling
  before enabling each signal's persistence.
- Verify fixed-range link round trips, chart and trace selection, focus and
  scroll, accessible details, and distinct failure outcomes in the MVC service.
  Use the existing Cucumber World and browser client.
