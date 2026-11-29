# Implementation queue

[Requirements](requirements.md) own the V1 product contract and open decisions.
This file contains the remaining feature steps, prerequisites, and acceptance
evidence. [AGENTS.md](../AGENTS.md) owns the implementation workflow.

## Continue from here

Say `Continue docs/review-and-plan.md`. Each continuation handles one step.

**Current step:** E-15 — Separate row refresh from log activity updates.

**Status:** ready.

**Next action:** After owner review, render log rows as soon as they are ready.
Refresh rows on the timer and refresh activity and the exact count on explicit
search or on demand.

### Resume context

- Use the existing MVC service, embedded locales, shared layouts and theme for
  E-15/E-17/E-20/E-21. Keep the
  [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
  and test direct fixed-range links, relative reloads and in-place paging.
  In prior validation, a direct German `GET /logs` with a `1ns` HTTP timeout
  returned an empty HTTP 504. Verify localized partial-page timeout feedback
  where the response reaches htmx.
- Keep [response byte budgeting and admission through response completion](agents/accepted-design/log-queries.md#response-work-after-repository-admission)
  deferred. Keep the total and chart tied to the same activity request.
- Use the log-only baseline when measuring the combined workload in E-19.
  A `make build` probe against signed Floci used 240,000 synthetic one-KiB logs
  at 2.88-second event-time spacing, with DuckDB at 256 MiB and one thread.
  At 500 mCPU and 512 MiB, first pages completed in 1.39–2.18 s, negative text
  searches in 3.28–3.92 s, and activity in 0.22–0.58 s during backup and
  ingestion. All 130 ten-record exports were acknowledged in 45 s, with
  0.31 s p95 latency. Peak cgroup memory was 458 MiB. The 163 MiB snapshot
  verified and 30,015 covered rows expired in 35.14 s. The final sampled WAL
  was 1.67 MiB and restore reached readiness in 2.69 s. Use the five-second
  query deadline and 30-second S3 timeout when repeating the baseline.
- Measure the live database, WAL, spill, snapshot, restore workspace and R2
  outage backlog as signals are added. The 7,364-record pilot replay measured
  database peaks of 13, 117 and 271 MiB for 1, 8 and 32 KiB log bodies.
  Log disk backpressure remains deferred at the measured pilot load.
  [Restore operations](operations.md#-restore-a-missing-duckdb-file)

## 1. Remaining steps

| Unit | Phase / entry | Remaining deliverable | Evidence to close |
| --- | --- | --- | --- |
| E-15 | P7; E-14 reviewed | Render log rows when ready and make timed refresh update rows. Refresh activity and the exact count on explicit search or on demand. | AC-013/AC-015/AC-016/AC-025/AC-027 log UI portions. Verify retained chart scope, retry, timestamps, paging and scroll preservation. |
| E-16 | P8; E-15 reviewed and trace fixtures, event time, support and duplicate policies recorded | Replace trace printing with bounded local persistence, preserving events/links and commit-backed responses. | Trace intake AC-001–AC-003 and AC-008, AC-012, AC-017. Verify typed nanosecond content after restart and snapshot restore. |
| E-17 | P8; E-16 reviewed | Add trace search and lookup through v1 gRPC and HTTP RPC and the multilingual MVC Traces page. | AC-005, trace portions of AC-001/AC-013/AC-015/AC-025/AC-027. Cross-service and UTC-midnight lookup, missing parent, large trace and restored records. |
| E-18 | P9; E-17 reviewed and metric fixtures, stream identity, event time, support and duplicate policies recorded | Replace metric printing with bounded local persistence and commit-backed responses. | Metric intake AC-001–AC-003 and AC-008, AC-012, AC-017. Verify typed nanosecond content after restart and snapshot restore. |
| E-19 | P9; E-18 reviewed | Add fixed gauge, rate, and histogram queries over representative go-service metric payloads. Verify the shared retained database and snapshot with all three signals. | AC-006/AC-020/AC-024, all-signal recovery and resource portions of AC-007–AC-013/AC-019. Hand-check resets, gaps, compatible histograms and lookback at the retention boundary. |
| E-20 | P10; E-19 reviewed | Add catalog validation and protocol-specific Overview panels over verified metric queries. | AC-023/AC-024/AC-027: HTTP-only, gRPC-only, dual and worker entries, uncatalogued telemetry, units, aggregation, bounded charts and no-data states. |
| E-21 | P10; E-20 reviewed | Complete linked investigation in the multilingual MVC site and the operator docs. | Full AC-013/AC-015/AC-016/AC-022/AC-025/AC-027 and remaining frontend AC-023/AC-024. |

## 2. Shared implementation and validation

- Reuse CGO, protected persistent storage, the shared release tooling, and the
  current R2 client and disposable Floci harness. Use the owning repository
  workflow and compare the consumed sibling and go-service revisions before
  implementation. [Existing integration surfaces](requirements.md#6-existing-integration-surfaces)
- Keep migration and restore lifecycle ordering explicit. Validate compatible
  backup reopening, unsupported schema handling, exclusive writing and
  shutdown with backup work active. The owner handles deployment and cutover.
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
