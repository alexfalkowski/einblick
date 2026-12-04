# Implementation queue

[Requirements](requirements.md) own the V1 product contract and open decisions.
This file contains the remaining feature steps, prerequisites, and acceptance
evidence. [AGENTS.md](../AGENTS.md) owns the implementation workflow.

## Continue from here

Say `Continue docs/review-and-plan.md`. Each continuation handles one step.

**Current step:** E-22 — Complete linked investigation and the operator docs.

**Status:** ready.

**Next action:** After owner review of E-21, carry the selected service,
protocol and applied interval through the linked browser views. Complete the
browser acceptance checks and operator docs.

### Resume context

- Use the existing MVC service, embedded locales, shared layouts and theme.
  Keep the [initial design reference](requirements.md#87-service-catalog-and-standard-ux)
  for comparison. Verify direct fixed-range links, relative reloads, in-place
  paging and localized partial-page timeout feedback.
- Follow the [accepted Metrics choices](agents/accepted-design/telemetry.md).
  Metrics uses service, time, and exact instance ID search and compares source
  instances on each runtime chart. Carry the applied context through investigation
  links.
- Keep [response byte budgeting and admission through response completion](agents/accepted-design/log-queries.md#response-work-after-repository-admission)
  deferred.

## 1. Remaining steps

| Unit | Phase / entry | Remaining deliverable | Evidence to close |
| --- | --- | --- | --- |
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
