# Implementation queue

[Requirements](requirements.md) own the V1 product contract and open decisions.
This file contains the remaining feature steps, prerequisites, and acceptance
evidence. [AGENTS.md](../AGENTS.md) owns the implementation workflow.

## Continue from here

Say `Continue docs/review-and-plan.md`. Each continuation handles one step.

**Current step:** E-13 — Restore a missing DuckDB file from R2 at startup.

**Status:** ready.

**Next action:** After owner review, restore the latest verified snapshot
before opening DuckDB. Exercise startup using an empty disposable volume
and the dedicated Floci backup fixture.

### Resume context

- The V1 redesign uses local DuckDB for the rolling query window and R2 for
  daily database snapshots and missing-file recovery. The clean cutover uses
  a fresh database and backup prefix.
  [Accepted design](agents/accepted-design/backups.md#startup-restore-for-duckdb-snapshots)
- The fresh bootstrap applies Goose version 1 and creates `logs`,
  `log_resources`, `log_scopes`, and migration history. Use
  `make features-backup` for signed Floci scenarios and `make features-storage`
  for schema and record recovery. The snapshot publisher and interrupted-upload
  recovery passed on this schema. Automatic startup restore is the next gate.
- The publisher uses a UTC capture timestamp and the SHA-256 of the closed
  copy in each immutable `.duckdb` object key. The publisher writes the
  `.duckdb.sha256` marker after verifying the uploaded bytes. It contains the
  lowercase SHA-256 and R2 ETag on separate lines.
  Discover completed objects under the configured prefix. During restore,
  check that the key and marker agree on the checksum, then verify the
  downloaded database against the checksum and ETag.
  Stage restore beside the live database for atomic installation. Keep backup
  staging on its separate quota-limited PVC. Size both volumes using measured
  retained bytes, including a full copy on the volume where the operation stages it.
- The disposable DuckDB 2.0.1 CLI probe used 210,000 synthetic logs with 1 KiB
  repeated-hash bodies and one thread.
  Explicit transaction around `COPY FROM DATABASE`, then `DETACH`, produced
  a 156 MiB snapshot in 2.81 s. A separate file reopened with all 210,000
  captured rows and excluded a later insert. A separate probe of the production
  copy helper at 256 MiB produced a 154 MiB snapshot in 5.29 s with 723 two-row
  transactions committing during the copy. The restored file included the one
  transaction committed before capture and contained zero partial transactions.
  This probe used direct DuckDB writes and no pod CPU cap.
- The live Einblick container had a 256 MiB memory request, 512 MiB memory
  limit, and 250 mCPU limit. Infraops configures DuckDB at 256 MiB. On the
  CLI fixture, the service-filtered first page ran out of managed memory at
  256 and 320 MiB. It completed in 0.54 s at 384 MiB, with 340 MiB peak CLI
  RSS. A candidate query that selects page IDs before reading full payloads
  matched the existing first page in 0.17 s at a 128 MiB limit and 57 MiB
  CLI RSS. Its no-match text query took 0.56 s at 256 MiB and 214 MiB CLI RSS.
  Test both paths on representative payloads under pod limits with ingestion
  and backup running. Use whole-process memory to choose DuckDB's limit.
- The 2026-11-23 pilot sample had 792 MiB available on the 1 GiB database claim
  at the observed workload. The earlier 7,364-record replay
  measured database peaks of 13, 117, and 271 MiB for 1, 8, and 32 KiB bodies.
  Include the live database, WAL, spill, completed snapshot, restore
  workspace, and R2 outage backlog in the new capacity measurement. Early
  log disk backpressure remains deferred at the measured pilot load. Until
  E-14, retained logs can outgrow the full-copy staging budget or R2
  verification timeout while ingestion continues. In E-14, verify that
  repeated retention cycles keep snapshots within both limits and preserve
  logs that have yet to be backed up. Admission policy needs an owner decision
  if the measured workload still exceeds either limit.
- Keep [response byte budgeting and admission through response completion](agents/accepted-design/log-queries.md#response-work-after-repository-admission)
  deferred. Keep the total and chart tied to the same activity request.
- Use the existing MVC service, embedded locales, shared layouts and theme for
  E-15/E-17/E-20/E-21. Keep the
  [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
  and test direct fixed-range links, relative reloads and in-place paging.
  In prior validation, a direct German `GET /logs` with a `1ns` HTTP timeout
  returned an empty HTTP 504. Verify localized partial-page timeout feedback
  where the response reaches htmx.

## 1. Remaining steps

| Unit | Phase / entry | Remaining deliverable | Evidence to close |
| --- | --- | --- | --- |
| E-13 | P7; E-12 reviewed | Restore the latest verified R2 snapshot at startup when the local file is missing. | AC-003/AC-011/AC-016/AC-017/AC-018/AC-020/AC-026 restore portions. Intact-file startup, empty prefix, corrupt or incompatible snapshot, interrupted restore and unavailable R2. Measure restored data and time to readiness. |
| E-14 | P7; E-13 reviewed | Serve and expire the rolling seven-day log window in local DuckDB. Derive the browser's oldest selectable date from local retention. | AC-004/AC-007/AC-010/AC-012/AC-013/AC-019/AC-020/AC-021. Verify repeat query latency, late arrivals during backup, stable paging and repeated expiry/checkpoint cycles. Confirm covered queries run during R2 outage. |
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
