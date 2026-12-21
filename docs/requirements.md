# Einblick product requirements

This specification defines the first version of Einblick and how to verify its
behavior. Requirement IDs and their acceptance scenarios are stable. See
[ingestion](ingestion.md), [queries](queries.md), [configuration](configuration.md)
and [operations](operations.md) for behavior available in the service today.

## Scope

Einblick serves a single installation of go-service applications. Operators can
find relevant logs, inspect distributed traces, open built-in metric charts and
browse events including confirmed deployments without writing queries or authoring dashboards.
The service acknowledges accepted telemetry after a local DuckDB commit,
queries a rolling local window and optionally uses R2 snapshots to recover a
missing database. Deployment readiness includes a measured one-application pilot.

The first version excludes multiple active writers, a second database backend,
remote queries over R2, continuous replication, site login, multi-tenant
administration, a query language, dashboard authoring and alert delivery.
OTLP intake uses gRPC. The browser runs on the embedded MVC site.

## Architecture and decisions

| ID | Decision |
| --- | --- |
| D-001 | Run Einblick as its own service and reuse go-service facilities. |
| D-002 | Run one instance with one DuckDB writer. |
| D-003 | Support logs, metrics and traces. |
| D-004 | Ship DuckDB and verify packaging, workload and sizing for the intended deployment. Allow development builds to select another storage module and run the shared behavior scenarios. |
| D-005 | Enable CGO for Einblick and preserve the shared build default. |
| D-006 | Publish a verified snapshot to R2 at least daily during healthy operation. Restore a missing local file at startup. Start cutover with fresh storage and an empty backup prefix. |
| D-007 | Bound query memory and tune latency with workload measurements. |
| D-008 | Expose standard OTLP/gRPC internally. |
| D-009 | Embed the frontend using go-service MVC and Web’s conventions. |
| D-010 | Use htmx for full and partial views and uPlot for built-in charts. |
| D-011 | Search seven days of event time by default. Configure R2 object-age expiration separately. |
| D-012 | Defer site authentication to shared go-service work. |
| D-013 | Keep DuckDB and its WAL on a persistent volume and closed snapshot copies in a bounded workspace. |
| D-014 | Acknowledge accepted telemetry after local commit. Publish backups asynchronously. |
| D-015 | Deliver intake, persistence, queries, backup and the frontend in bounded increments. |
| D-016 | Use the service catalog and go-service instrumentation to provide ready-made views. |
| D-017 | Use go-micro-s3/client for R2 without either AWS Go SDK in its runtime path. |
| D-018 | Reuse rolling updates with one active writer, graceful shutdown and bounded startup. |
| D-019 | Retain signed structured JSON CloudEvents and SDK-validated CDEvents on the internal HTTP route. Only confirmed deployments supply service, environment and artifact fields for Metrics badges. Apply the same event-time retention and snapshot coverage rules as for telemetry. |
| D-020 | Reuse [identical telemetry headers](agents/accepted-design/telemetry.md#shared-telemetry-headers) within each signal. Store searchable log and span fields and numeric metric readings in native DuckDB columns. Keep metric point attributes and recorded histogram distributions in JSON and the remaining signal fields in binary Protobuf. Use Zstandard for log messages, binary log and span payloads, histogram distributions, and event data and extensions. Let DuckDB choose compression for the other columns. Release v3 with revised bootstrap migrations and a [fresh start](agents/accepted-design/backups.md#v3-storage-cutover). |

DuckDB owns the consistent database copy and its recovery files. The backup
worker owns scheduling, identity and staging. The R2 adapter transfers and
verifies each closed copy. Startup restores before opening DuckDB and running
migrations. Browser and API queries use the local database.

Use the standard OpenTelemetry contracts for
[OTLP transport](https://opentelemetry.io/docs/specs/otlp/),
[logs](https://opentelemetry.io/docs/specs/otel/logs/data-model/),
[traces](https://github.com/open-telemetry/opentelemetry-proto/blob/main/opentelemetry/proto/trace/v1/trace.proto)
and [metrics](https://opentelemetry.io/docs/specs/otel/metrics/data-model/).
Derive the built-in charts from the instruments emitted by the pinned
go-service dependency. Keep owner-approved implementation decisions in
[accepted design](agents/accepted-design.md).

## 8. Functional requirements

### 8.1 Ingestion

- **ING-001 — Standard transport.** Expose the standard OTLP/gRPC export services for logs, metrics, and traces. Existing go-service clients must not need custom exporters.
- **ING-002 — Commit acknowledgement.** In durable v1, a successful response must mean the accepted records have committed to local persistent DuckDB storage. An in-memory queue alone is insufficient.
- **ING-003 — Protocol responses.** Report invalid, unsupported, partially accepted, and temporarily unavailable input using the appropriate OTLP responses. Valid empty requests must be handled according to OTLP.
- **ING-004 — Bounded input.** Use go-service's request-size and rate limits, including the message-size limit after decompression. No custom record-count, output-size or concurrency caps are selected. Measure decoding and buffering against the intended service memory budget as load increases.
- **ING-005 — Backpressure.** When local capacity cannot safely accept a request, return an appropriate retryable OTLP failure. Do not silently discard already accepted records to make room.
- **ING-006 — Gzip.** Support the compression behavior needed by the standard OTLP/gRPC clients, including gzip.
- **ING-007 — Internal exposure.** Expose ingestion through an internal cluster service. Public browser ingress must not implicitly expose the OTLP listener.
- **ING-008 — Client configuration.** Configure logger, metrics, and tracer OTLP endpoints explicitly using supported go-service configuration. Do not assume generic OTEL endpoint environment variables override that configuration.
- **ING-009 — Signed events.** Require webhook signing configuration at startup for internal `POST /events`. Accept signed structured CloudEvents 1.0 with optional JSON data. Types in the CDEvents namespaces must match the enclosed CDEvent, including the producer timestamp. Delegate CDEvents decoding and schema validation to the [pinned SDK](agents/accepted-design/telemetry.md#confirmed-deployments) and require its `v05.SpecVersion`. For confirmed service deployments, upgrades and rollbacks, Infraops supplies the exact OpenTelemetry service name as the subject ID, the environment and the artifact.
- **ING-010 — Durable event delivery.** Acknowledge events after local commit. Preserve envelope attributes, extensions, JSON data and separate occurrence and receipt times. If a plain CloudEvent omits time, mark the first receipt as its occurrence time for search and retention. An identical replay of a retained source and ID succeeds, including after restore. Changed envelope attributes, extensions or data under the same identity return HTTP 409.

### 8.2 Telemetry representation

- **DAT-001 — Shared identity.** Preserve service, instance, deployment-environment, resource, and instrumentation-scope identity. Logs and spans must retain their trace/span correlation identifiers.
- **DAT-002 — Typed values.** Preserve attribute and log-body types supported by the chosen ingestion contract. Do not flatten all attributes into strings or lose integer precision.
- **DAT-003 — Time precision.** Preserve nanosecond timestamps independently of convenience display types. Verify the selected DuckDB Go driver's timestamp binding behavior before relying on time.Time or SQL TIMESTAMP alone.
- **DAT-004 — Receipt time.** Store server receipt time separately from the client event time. Preserve the event-time selection and missing-value fallback for each signal. Apply the documented event-time retention and use receipt time for ingestion-delay diagnostics.
- **DAT-005 — Metric types.** Correctly support the numeric gauges, sums, and explicit-bucket histograms produced by the initial go-service clients, including integer and floating-point values where applicable.
- **DAT-006 — Explicit support boundary.** Report unsupported metric shapes and other rejected values according to the documented ingestion contract.
- **DAT-007 — Snapshot compatibility.** Identify the database schema and engine compatibility of a usable snapshot. Verify restore across the supported upgrade path. The v3 storage cutover uses a fresh database and backup prefix.
- **DAT-008 — Complete supported content.** Preserve supported span events/links, metric histogram fields and exemplars, and log correlation fields needed for investigation. Identify intentional omissions explicitly rather than letting a row mapping silently discard them.

The exact SQL schema and typed-attribute representation are implementation design work. The requirements above take precedence over convenient but lossy mappings.

### 8.3 Query behavior

- **QRY-001 — Time and service selection.** Support an explicit time range and service selection through a versioned protobuf API exposed over gRPC and HTTP RPC. Recent-log ranges use start-inclusive and end-exclusive protobuf Timestamps, represented as RFC 3339 with nanosecond precision in protobuf JSON. Preserve exact absolute bounds for pagination and historical investigation. MVC controllers reuse the unversioned query operation directly. See the [query contract](queries.md).
- **QRY-002 — Logs.** Support service, severity, text, and trace-ID filtering, a latest-first result order, and bounded stable pagination using event-time/ID keysets. New committed records behind the cursor may enter later pages; records ahead require a fresh query. Existing records must not repeat across pages. Pagination does not freeze membership or coordinate with ingestion.
- **QRY-003 — Traces.** Expose ID-only trace lookup and paginated search by service, operation, minimum duration, and OTLP status through the versioned query API over gRPC and HTTP RPC. Match all search filters on the same span and show the latest matching span per trace. Return all retained spans for the ID across services in one response, independent of the search interval. Group them by resource and instrumentation scope, ordered by start time within each scope.
- **QRY-004 — Trace completeness.** Make the search interval and trace lookup scope visible. Do not imply a trace is complete when parents or other spans may have expired or never arrived.
- **QRY-005 — Metrics.** Discover retained native instruments and query their series through the versioned API over gRPC and HTTP RPC. Expose fixed latest-value, rate and histogram percentile calculations. Return typed series context and coverage, and separate streams before applying any requested aggregation. [Metric series queries](queries.md#-query-metric-series-through-the-api)
- **QRY-006 — Metric correctness.** Respect cumulative versus delta temporality, counter resets/start times, gaps, and compatible histogram boundaries. Do not average precomputed percentiles or treat bucket counts as ordinary observations. Fetch any lookback points needed for rate calculations.
- **QRY-007 — Database execution.** Use database operators for query execution. Small telemetry-domain calculations are expected; a second general-purpose query execution pipeline is not.
- **QRY-008 — Consistent local reads.** While ingestion, snapshot creation and retention run, each query sees a consistent set of local records without duplicates or omissions caused by storage maintenance.
- **QRY-009 — Bounded work.** Enforce page and time range limits for searches. Require a positive integer for `queries.concurrency` at startup and share that limit across all local queries. Include the wait for a slot in each query timeout. Keep query and backup work within the ingestion resource budget.
- **QRY-010 — Explicit failures.** Distinguish empty results, expired history, unavailable storage and cancelled queries. If a query returns partial coverage, identify it explicitly.
- **QRY-011 — Controlled query surface.** Serve the fixed browser workflows through server-owned parameterized queries. A public arbitrary-SQL endpoint is outside scope.
- **QRY-012 — Local history.** Execute searches, activity counts and dashboard queries for retained data in local DuckDB. Limit new browser searches to the configured local lookback.
- **QRY-013 — Built-in go-service metric queries.** Define and verify the native metric names, resource/scope attributes, units, temporality, and dimensions used by each standard panel against supported go-service payloads. Convert units for display and aggregate compatible histogram buckets before calculating percentiles. Do not infer all-request rates or error percentages from sampled traces.
- **QRY-014 — Investigation context.** Offer exact instance entry and a picker on Metrics, Logs and Traces. List every instance reporting that page’s signal for the applied service and time range. On Traces, offer exact operation entry and a searchable picker of distinct root span names observed across the retained interval for the applied service, instance and protocol. Selecting or clearing an instance or operation preserves the other applied filters and exact time bounds. Restart paginated searches on the first page. Preserve service, instance, protocol, and absolute time context when moving between views or following a chart selection. A distributed-trace lookup may include other services in that trace. Keep the originating investigation context for return navigation and show the lookup scope.
- **QRY-015 — Event history.** Query retained events by occurrence time with exact source, type, subject, ID, service and environment ID filters. Read metadata for searches and activity counts without scanning JSON data. Order results newest first, using source and ID to break ties. Preserve the filters and exact bounds across pages and show each matching event once while paging. Apply the shared read limits, deadline and event retention cutoff.
- **QRY-016 — API authentication.** Require a valid opaque bearer token for every versioned HTTP query. Reject startup if HTTP is enabled without opaque authentication. Keep token hashes in private configuration. Internal gRPC queries, OTLP ingestion and browser pages do not require the HTTP token.

### 8.4 Local persistence and backups

- **STO-001 — Persistent local path.** Place the DuckDB database and its engine-managed recovery files on a writable persistent volume.
- **STO-002 — Stable snapshot identity.** Give each completed snapshot an immutable R2 object identity. Reconcile retries for the same snapshot against the expected bytes.
- **STO-003 — Backup scheduling.** When R2 backups are configured, publish a snapshot at least daily during healthy operation. Discover the newest verified capture from the R2 object keys and verification markers after restart. During incomplete discovery, failure logs report the last recovery point verified by the current worker, when available. Retry interrupted publication with bounded backoff. After a staged copy verifies, schedule any overdue fresh capture in a separate pass.
- **STO-004 — Consistent snapshot.** Use DuckDB to create a self-contained database file at a consistent committed view. Close the copy before it becomes eligible for upload.
- **STO-005 — Upload confirmation.** Make a completed snapshot eligible for restore once R2 has confirmed publication and its bytes have been verified.
- **STO-006 — Safe expiration.** Expire records outside local retention once they are covered by a verified snapshot when backup is configured. Determine coverage from the captured database so writes committed during upload remain protected by a later backup. Log per-signal local expiration failures and leave affected rows eligible for the next normal expiration pass. A local expiration failure after successful remote verification leaves that publication valid.
- **STO-007 — Event-time retention.** Use each signal's documented event timestamp for the rolling local search window. Allow a shorter test window. R2 snapshot age has a separate expiration policy.
- **STO-008 — Retry identity.** Reuse the same R2 object key on retry. Use an application-controlled content identity/checksum where needed; do not assume a multipart ETag is an ordinary file checksum.
- **STO-009 — Startup restore.** Before DuckDB can create a file, check the configured live path. Open an existing file locally. With backup enabled and the file missing, restore the latest verified snapshot to a temporary file, verify integrity and compatibility, then install it atomically before readiness. Initialize an empty database when R2 confirms there is no completed compressed backup. Surface discovery or restore failures and keep startup unready.
- **STO-010 — Local window.** Retain a rolling seven days of searchable telemetry in normal operation. Keep one authoritative copy for queries in local DuckDB. Expiration honors STO-006.
- **STO-011 — Temporary files.** Bound snapshot and restore workspace. Clean incomplete or abandoned derivatives while preserving files still in use.
- **STO-012 — Standard remote access.** Use the existing lean Go S3 client for R2 transfers, verification and backup discovery. Use a DuckDB-supported copy method to produce the snapshot.
- **STO-013 — No AWS Go SDK.** The service's R2 runtime path must not import aws-sdk-go or aws-sdk-go-v2, including through a wrapper. Use of the S3 API and SigV4 is expected and is separate from an SDK dependency. Record the selected version, runtime dependency graph, and linked binary delta; do not count test/tool-only modules as linked code. Keep any reusable storage package opt-in.
- **STO-014 — Bounded object transfers.** Upload closed files without reading the whole object into Go memory. Support cancellation/deadlines, streaming downloads, bounded/tunable multipart concurrency and buffers, paginated listing, metadata/HEAD reconciliation, and deletion. Configure endpoint, region, and addressing for R2. Bound publication and restore retries and avoid multiplying client and job retries.
- **STO-015 — R2 client validation.** Verify the pinned client’s requests and error handling against the R2 S3 API. Exercise conditional creation, multipart completion and abort, interrupted and ambiguous uploads, checksum verification, pagination, cancellation and error classification with Floci. Verify that a streamed snapshot can be reopened on a fresh volume. [Cloudflare R2 S3 API](https://developers.cloudflare.com/r2/api/s3/api/)
- **STO-016 — Compressed snapshots.** Select the streaming codec for new snapshots with `backup.compressor`, which accepts `zstd` (the default), `s2`, or `snappy`. End each key with `.duckdb.<codec>`. Discover completed snapshots across all three formats and require a matching verification marker for restore. Select the decoder from the suffix, verify the stored bytes, and resume staged uploads with their original identity. Skip retired `.duckdb` and `.duckdb.zst` files during discovery and staged retries.

### 8.5 Retention and delivery semantics

- **LIF-001 — Configurable retention.** Configure local event-time retention independently of the R2 snapshot expiration rule managed through Infraops.
- **LIF-002 — Expiration semantics.** R2 snapshot expiration is based on object age and is asynchronous. A retained snapshot may contain records outside the current local search window. Infraops owns the full rule set. Follow its explicit procedure to disable or remove a rule and verify the remote result.
- **LIF-003 — Late/skewed input policy.** Define accepted lateness, missing timestamps, and future clock skew. Apply the chosen policy consistently and report rejection through OTLP.
- **LIF-004 — Signal-specific duplicates.** Define how OTLP retry duplicates affect each signal, including retries after restore and local expiration.
- **LIF-005 — Observable expiration.** Keep intentional expiration, confirmed absence of a completed backup, and storage failures distinguishable.

### 8.6 Embedded frontend

- **WEB-001 — Existing MVC pattern.** Use go-service MVC, embedded Go templates/assets, and the web service's full-page/partial-view conventions. Partial views target the browser assets shipped with the same release. Users may need to reload open tabs after an upgrade.
- **WEB-002 — Small frontend.** Use a lightweight browser stack with built-in charts. Load pinned htmx and the daisyUI component styles from jsDelivr with Subresource Integrity, following Web. Load the Lucide icon font stylesheet the same way on all four views, and uPlot on Metrics. Use the [Einblick theme](agents/accepted-design/log-queries.md#browser-appearance) with neutral surfaces and indigo accents across all browser pages. Default to Soft Silver and follow the browser’s dark mode preference with Graphite. Full-page queries work when the CDN is unavailable. Include the licenses for any third-party assets shipped with the service.
- **WEB-003 — Connected investigation.** Provide navigation from a log's trace ID to the trace and from a trace to related logs. Preserve useful investigation context in shareable URLs and return navigation.
- **WEB-004 — File-based credentials.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-005 — Password verification.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-006 — Session memory.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-007 — Session boundaries.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-008 — Cookie properties.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-009 — Full authentication coverage.** Reserved; site authentication is outside v1 under WEB-012.
- **WEB-010 — Safe rendering.** Render telemetry through escaping templates. Treat log bodies, attributes, errors, and span names as content, not trusted HTML.
- **WEB-011 — Useful status.** Make incomplete query coverage, query cancellation, and ingestion or backup delays visible when they affect interpretation. Show **Partial range** beside the page title when local retention clips the search. Return HTTP 503 for browser query timeouts across all four views, including when the HTTP request deadline has expired. Show a localized red timeout pill beside the page title. On a full-page timeout, render the usual search controls with the selected filters and the local retention cutoff for Custom dates. Show the usual empty state for Logs, Traces and Events and empty plots for the configured Metrics charts. An in-page search timeout keeps the displayed charts and tables.
- **WEB-012 — Auth deferred.** V1 must run its site without a login page, mounted UI credential file, or browser-session subsystem. Future site authentication is separate shared go-service work. This does not remove R2 credentials or decide internal ingestion TLS/authentication.
- **WEB-013 — Ready-made service views.** Every configured service has Metrics, Logs, and Traces views. Render the standard protocol panels automatically from its catalog entry. On Metrics, let operators collapse and expand Inbound, Outbound and System independently. Users do not author SQL, panels, or dashboards to obtain the initial experience.
- **WEB-014 — Chart behavior.** Show units beside chart headings, display all time-based rates per minute, explain the scope in heading tooltips, and use a shared time axis. Show bucket readings and coverage in a popup on hover or keyboard focus. Plot unrounded readings. On interactive Duration charts, let operators toggle p50, p95 and p99 by pointer or keyboard. Rescale to the visible lines and restore all three when the last one is turned off. Use compact, localized axis labels and readable numbers in popups and bucket labels. Use range labels for extreme values and distinguish small nonzero readings from zero. Align plots in each row and keep their height consistent on refresh. Leave empty buckets as gaps and show their exact interval on inspection. Show a single empty state when a successful query finds no dashboard readings. Support selecting a narrower time range and provide a route into matching logs/traces. Render the applied filters and results together when opening Logs, Metrics, and Traces. Keep existing results visible during in-page searches and offer a way to retry a failure. Use Search to retry an in-page search timeout. Bound and downsample chart results on the server. For one-hour ranges in Metrics, Logs, Traces, Events and the metric series API, use UTC minute buckets and clip the first and last to the exact range.
- **WEB-015 — Log and trace details.** Show bounded, latest-first log results with recorded request durations. Open a selected log in a responsive details drawer with the complete message, available request status and duration, structured attributes and source details, exact timestamps, and correlation IDs. Let users find related logs in the same search window using the record's trace ID. At `/traces`, show the matching span's status and duration in the results. Open the waterfall over the current view and show the selected span's attributes, source, timing, IDs and events alongside related-log navigation. Load all retained spans when the drawer opens and show them on one time scale. Apply the shared browser request deadline and offer retry when the lookup times out.
- **WEB-016 — Interpretable states.** Distinguish no samples, zero values, query errors, incomplete coverage, and stale signals. Preserve visible selection context across navigation. Use responsive layouts, labelled controls, readable contrast, and keyboard-operable navigation. Give search text fields across Metrics, Logs, and Traces consistent, localized placeholders that describe the match or show the expected format. Label the Logs message filter **Message**. Give charts textual labels and readings that users can inspect with a pointer or keyboard. Use consistent headings and color markers for tooltips and chart popups. Match the active theme and respect reduced motion preferences.
- **WEB-017 — Multilingual pages.** Follow Web's go-service i18n/MVC pattern: embed English, German and Spanish translation catalogs, negotiate the browser's preferred language, and use English as the fallback. Localize page titles, navigation, controls, chart labels, accessibility text and loading/empty/error/status messages in full pages and partial views. Keep telemetry content, service identities and technical identifiers in their original form. Verify supported languages, fallback and response language/cache metadata through the existing feature harness as each page is introduced.
- **WEB-018 — Browser HTTP errors.** Use localized fallback pages for HTTP 400, 404, 405, 410, 413, 429, 500, 503 and 504. Preserve the status and headers, including `Allow` on 405 and `Retry-After` on 429. Use the shared navigation. Display the message and status side by side on wide screens and stack them on narrow screens. A missing address returns 404 with **Open Logs**. A rate-limited visit shows **Too many requests**, the wait when available and **Try again** for the same URL, even when asset requests are limited. Keep displayed results on in-page failures and show the localized message with **Open Logs** for a 404 or **Try again** for other manual errors. Keep query-specific error views and standard HTTP errors for non-browser requests.
- **WEB-019 — Build version.** Show a tag icon and the running build version at the right edge of the shared header on every full browser page, including the missing-page view. On narrow screens, place the navigation tabs below the wordmark and version. Use a localized development label for unversioned builds.
- **WEB-020 — Events view.** Show event time, type and subject or ID. Show action, service, environment and artifact for deployments. Use the shared results table, searchable activity chart and count, and Auto-refresh controls. Each bar counts matching events across all pages by occurrence time. Show exact occurrence and receipt times, the source, ID and envelope metadata in a drawer. Identify when receipt time supplied the occurrence time. For deployments, show the resulting artifact and offer links to Logs and Traces and, for services with a configured dashboard, Metrics. Carry the event's service and exact applied time range into each view without the Events environment filter. Preserve the event's environment in the details and show empty, partial, expired and failed searches distinctly.
- **WEB-021 — Deployments on Metrics charts.** Show retained deployments on the charts for the applied service and time range, including when a worker is selected. Keep badges in one row above each plot. Group badges that would overlap at the displayed width. In every badge, show each action present in deployment, upgrade and rollback order, with its icon followed by its own count, including 1. Hover or focus a group for its time range and action counts. Open it with a click or Enter to inspect each event. Show a synchronized dashed guide across charts only while inspecting an individual deployment at its exact occurrence time. Keep the action, exact UTC occurrence time, environment and artifact accessible by pointer and keyboard. In the HTML fallback, show every event under **Deployment details** and keep badges hidden until the browser can group them. Preserve bucket actions and metric gaps. Use Events to browse deployment history.

### 8.7 Service catalog and standard UX

Operators maintain the [service catalog](configuration.md#-service-catalog)
with the services they investigate and their monitored server transports.

- **CAT-001 — Minimal declaration.** Require a unique nonempty id and explicit transports list containing http and/or grpc; an empty list is valid for a worker without monitored incoming request traffic. Missing configuration must not silently mean both protocols. Prefer the list over a special both enum.
- **CAT-002 — Selection meaning.** Match the catalog ID to the exact OpenTelemetry `service.name`. Include all instances unless the user selects an instance. Do not assume a Prometheus job label or the presence of service.namespace/Kubernetes attributes that clients do not emit.
- **CAT-003 — Startup validation.** Reject blank or duplicate IDs, missing transport lists, and duplicate or unknown transport entries with actionable configuration errors. Use existing go-service config conventions rather than introducing a config engine.
- **CAT-004 — Transport-driven metrics.** Show HTTP and gRPC server groups only when configured. Order HTTP charts as Request rate, Error share, Duration and Failed requests. For gRPC, use Call rate and Failed calls. Show completions and failures per minute, the percentage that failed and p95 duration alongside p50 and p99. Keep inbound HTTP 4xx and 5xx separate. A failure percentage requires positive traffic and complete outcome coverage. For inbound and outbound requests and operations, count each series from its first observed bucket or from the start of the range if it has a retained earlier reading. Count it through the last bucket in which its identified instance reports any metric in the selection. Preserve gaps between reports. A worker with an empty transports list still has runtime context, Logs, and Traces.
- **CAT-005 — Shared standard profile.** Ship one server-owned go-service metric profile so adding a service with the same instrumentation needs no custom queries. Group server panels under Inbound. Show HTTP, gRPC, SQL and Redis clients under Outbound when matching telemetry is present. Use the same request chart order for clients. For SQL and Redis, use Operation rate and Failed operations. Show four additional pool charts inside each SQL or Redis panel when that client reports pool metrics. Include open connections with idle and in-use readings, waits per minute, average wait duration, and either SQL pool utilization or Redis pool timeouts. If only pool metrics are reported, keep all four request charts visible with gaps and show **No samples** on bucket hover or focus. Put Go runtime, Filesystem and Host under System after the request groups, with four visible charts per group. Go runtime shows memory, goroutines, heap allocation rate and GC pause p95 when reported, or heap allocation throughput when pause histograms are absent. Filesystem shows utilization, available space, space consumption rate in MiB/min and total capacity. Host shows process CPU, host CPU, available memory and network throughput. Show Filesystem and Host when matching telemetry is present. Use one reporting instance and device per mount path and bucket.
- **CAT-006 — Presentation scope.** Catalog membership determines navigation and standard panel groups, not ingestion acceptance. Retain otherwise supported telemetry from unconfigured services; it remains queryable through supported service/time query operations. The catalog is not an authorization boundary.

Metrics opens on the first configured service. Logs and Traces default to
**All services**, including unconfigured and unnamed sources. On successful
Logs and Traces pages, the **Service** dropdown offers configured services and
**All services**. A direct URL can filter results by an unconfigured service.
Submitting **Search** from that page with **All services** selected searches
all services. [Shared Logs and Traces navigation](agents/accepted-design/log-queries.md#shared-logs-and-traces-navigation)

Service, protocol and instance filters apply server-side. All protocols
includes records without a recognized protocol.
Go runtime shows a service overview when Instance ID is blank. For each bucket,
show the highest per-instance memory, goroutine count and GC pause p95, and sum
per-instance allocation rates and throughput. Host shows the highest process
CPU, host CPU and per-direction network rates, and the lowest available host
memory. Calculate these readings within each reporter before comparing them.
Offer every reporting instance's exact ID
in the Instance ID field for the applied service and time range.
Selecting an ID filters the Metrics page. Clearing it restores the overview.
Explain the overview and exact-instance readings in the chart tooltips.

The [working MVC site](../internal/site) with real telemetry is the visual
reference for browser changes. Pair search labels with outline icons on
all four views.

#### Time controls

Use the same time controls across the four views. Default to the last hour
and offer `15m`, `1h`, `3h`, `6h`, `12h`, `24h`, `3d` and `7d` within the
configured limit. Use **Recent** with the full limit when it is under 15 minutes.
Mark the selected preset with a raised button and a checkmark. Separate
**Custom** from the presets with a divider and give it a calendar icon.

A URL with `window` reloads a fresh rolling search. Absolute
`start_time` and `end_time` preserve a fixed interval, including chart
selections. A supplied `window` takes precedence. Continuations can use
the applied bounds while remembering the preset for the next search.

Use the browser’s time zone for displayed times and Custom inputs, and
absolute timestamps for submissions and shared URLs. New Custom searches
respect local lookback and maximum interval length.

Show a thin loading bar below the heading in all four views during page
initialization, searches and refreshes. Keep it still when the browser
requests reduced motion. Keep the current results visible until the new
results arrive.

Show the rows, activity chart and count together when opening Logs, Traces
and Events and on Search and refresh. Keep the previous result if an in-page
update fails. Offer a retry for failed manual searches. In-page pagination
retains the chart and count. Auto-refresh defaults to Off and offers 15s, 30s
and 60s. After a failed timed update, show a localized **Refresh failed** or
**Query timed out** pill beside the page title and keep retrying. Honor valid
`Retry-After` values in seconds or as an HTTP date with explicit `GMT` on
HTTP 408, 429, 503 and 504 responses. Clear the pill after a successful update.
Remember the selected interval across navigation and reloads in the same
browser tab.
Refresh the applied query in place, prioritize the latest explicit search
and keep the controls available during in-page queries. [Browser query workflows](queries.md)

### 8.8 R2 client selection

Use the [pinned go-micro-s3/client module](../go.mod) for streaming transfers,
conditional writes and metadata checks. Verify the stored bytes with SHA-256
before publishing a marker. The [request timeout](configuration.md#-daily-duckdb-backups)
also bounds multipart cleanup after cancellation. STO-014 and STO-015 cover
transfer and recovery checks. Use Floci for the repository’s R2 tests.

## 9. Durability and recovery contract

The acknowledgement boundary is a successful local DuckDB commit. Validate
snapshot recovery against the supported schema and runtime. The v3 cutover
starts with fresh storage. [Upgrade and restore guidance](operations.md#-upgrade-to-v3)

| Failure | Expected outcome |
| --- | --- |
| Request fails before local commit | No success acknowledgement; standard client retry behavior applies. |
| Process/container crashes after commit | Reopen the same persistent database, allow DuckDB recovery, and recover committed records. |
| Snapshot creation or upload is interrupted | Keep the latest verified backup eligible for restore. Clean up incomplete work and retry safely. |
| Pod is replaced or rescheduled, persistent volume intact | Reopen the existing database directly. |
| Local database file is absent and R2 has a verified backup | Restore and verify the newest completed snapshot before serving traffic. |
| Fresh installation and R2 confirms there is no completed snapshot | Create a fresh local database. |
| Database file is absent and R2 is unavailable or restore fails | Stay unready and expose the recovery failure. |
| R2 is temporarily unavailable with a healthy local database | Continue local searches and ingestion while capacity permits. Report the R2 failure and include backup age when the current worker has a last verified capture to report. |
| Snapshot staging is unusable with a healthy local database | Continue local searches and ingestion while capacity permits. Report the staging failure from the backup worker. |
| Capacity is exhausted | Reject new ingestion with a retryable response and preserve already accepted records. |

After permanent volume loss, the recoverable point is the capture time of the
newest verified snapshot. Writes committed after it may be lost. Recovery
includes the time to download and open the snapshot. Measure both outcomes on
a replacement volume. Ordinary restart, queries and shutdown use local
storage. OTLP retries may still produce duplicate records under the signal's
delivery policy.

## 10. Resource, latency, and operational requirements

- **OPS-001 — Tunable memory.** Keep recent data disk-backed and use configurable DuckDB memory and thread settings. Trade query speed for memory where supported.
- **OPS-002 — Whole-process budget.** Account for Go allocations, DuckDB/native allocations, ingestion decoding, backup buffers, and query workspace. Neither the Go heap setting nor DuckDB's memory_limit alone is a strict whole-process limit.
- **OPS-003 — Ingestion priority.** Bound historical-query concurrency and expensive work so a browser query cannot consume all resources intended for ingestion and upload.
- **OPS-004 — Capacity behavior.** Define high-water behavior for the persistent volume and temporary workspace. Preserve pending accepted data, reclaim safe cache/workspace first, and apply backpressure before unsafe exhaustion.
- **OPS-005 — Observable operation.** Expose ingestion volume, backup outcome and verified capture time and age as defined by STO-003, disk headroom, query duration/failures/cancellation, and startup recovery outcome. Identify DuckDB migration and snapshot publication root spans with distinct Einblick instrumentation scopes.
- **OPS-006 — Independent diagnostics.** Emit operational logs to stdout and provide independent health and metrics visibility. Require OTLP application logging so Einblick's own operational logs are searchable. Keep diagnostics from processing marked self-exports and OpenTelemetry exporter failures on stdout to end the feedback path.
- **OPS-007 — Health policy.** Keep local ingestion and queries available during snapshot publication failures, including R2 and staging errors, while the local database is usable and sufficient local capacity remains. Startup readiness must reflect completion of required local recovery.
- **OPS-008 — Measured sizing.** Establish initial budgets and query expectations from the one-application pilot. Do not promise a fixed full-window RAM footprint or production query percentile from the current replica inventory.

No production CPU, RAM, disk size, ingestion-throughput guarantee, or query-latency SLO has been established. A lower memory setting may cause slower queries or explicit resource-limit failures; it does not guarantee every arbitrarily large query can complete.

## 11. Installation decisions

Deployment needs a browser ingress domain, an internal OTLP authentication
and TLS policy, and ownership of the data volume and R2 prefix. Use mounted
credential sources. Set local capacity, R2 expiration, retention and query
budgets from the actual workload and the recovery window. See
[configuration](configuration.md) and [workload sizing](operations.md#-combined-workload-sizing).

## 12. Deployment and build requirements

- **DEP-001 — Per-service CGO opt-in.** Keep the root Makefile's existing `static=0` setting for Docker build/test/release paths. The owner validates the resulting native service image at deployment. Preserve the shared default for other services.
- **DEP-002 — Actual native packaging.** Pin a compatible DuckDB Go driver and bundled engine. Demonstrate the target runtime image has the required native runtime support; a statically linked DuckDB library alone does not establish a fully static executable.
- **DEP-003 — Local database startup.** Open DuckDB with its packaged native runtime. The backup adapter owns object transfers, and query startup requires only the local engine.
- **DEP-004 — Persistent volume.** Use infraops' delivered optional `storage` capability to provision and mount persistent application storage explicitly. Set capacity and a dedicated data path; select the provisioning profile for the installation. Preserve claim identity across pod replacement and document protection, migration and deletion behavior. An ephemeral-storage request/limit is not a substitute.
- **DEP-005 — One writer.** Reuse the existing one-replica rolling-update configuration and ensure only one process holds the DuckDB database for writing. Replacement processes may overlap during shutdown/startup; handle temporary database-lock unavailability within bounded startup and keep intake unready until database access and recovery succeed. Validate this handoff with the actual persistent volume.
- **DEP-006 — Standard runtime integration.** Use the existing go-service server/config/DI/lifecycle patterns and the owning repositories' supported build and validation workflows. Before enabling storage, verify storage-aware release tooling in every configuration-writing pipeline and record actual tool/image revisions. Demonstrate that version updates for this or another application preserve every application's storage settings, including optional-profile presence.
- **DEP-007 — Separate network surfaces.** Provide internal gRPC ingestion and browser access through their appropriate services/ingress, with site authentication deferred under D-012. Align the app's actual listeners with configured probes.
- **DEP-008 — Secret and file access.** Mount R2 and any selected ingestion secrets read-only, keep writable files under the data/workspace mounts, and verify non-root volume permissions. When the backup workspace volume is unmounted, ensure the workspace path is absent, denies traversal to the service user, or is on a read-only filesystem.
- **DEP-009 — Deployment platforms.** Retain the current Linux amd64/arm64 image matrix. Local development also uses native macOS arm64. Validate each required runtime with the CGO-enabled packaging. The owner will validate the deployed platforms/runtime; deployment does not become a prerequisite for the repository feature queue.
- **DEP-010 — Bounded shutdown and startup.** On graceful termination, stop accepting intake, finish or safely fail in-flight work, stop database users and close DuckDB before process exit within the configured termination grace. Align probes, bounded startup/lock handling and recovery with the existing rollout configuration. Exercise delayed shutdown and replacement startup; graceful-close expectations do not replace crash-recovery requirements or promise uninterrupted ingestion.

Current go-service constraint: OTLP/gRPC exporters with configured headers require TLS for non-loopback endpoints. A cluster DNS address does not bypass that validation. If header-based ingestion authentication is selected, include certificate provisioning and client trust in the rollout.

## 13. Acceptance scenarios

The scenarios describe observable acceptance criteria. Verify repository
behavior through the existing feature groups. AC-018 also calls for checks on
the intended deployment and persistent volume. [Repository validation](development.md#-tests-and-checks)

| ID | Observable scenario and expected result | Requirements |
| --- | --- | --- |
| AC-001 | A standard go-service client sends logs, metrics, and traces over gRPC, including gzip; supported records are queryable after successful acknowledgement. | ING-001, ING-002, ING-006, DAT-005 |
| AC-002 | Invalid, unsupported, empty, and capacity-rejected exports produce the documented OTLP responses; rejected records are not silently counted as stored. | ING-003, ING-004, ING-005, DAT-006 |
| AC-003 | A representative sample retains its typed content and precision in local queries and after restoration from an R2 snapshot. | DAT-001, DAT-002, DAT-003, DAT-007, DAT-008 |
| AC-004 | Matching logs are returned latest first with bounded keyset pagination and no repeated records. Arrivals behind the cursor can enter later pages; a fresh query reveals arrivals ahead. Page counts and ordering follow that policy as records arrive. | QRY-001, QRY-002, QRY-009 |
| AC-005 | Looking up a trace ID returns retained spans across services and midnight, grouped by resource and scope. Each scope and the cross-service waterfall use span start-time order. A missing parent is identified even after restore. | QRY-003, QRY-004, STO-007 |
| AC-006 | Gauge charts, cumulative/delta sums, reset counters, gaps, and compatible/incompatible histogram examples produce the documented results or explicit unsupported-query outcome. | QRY-005, QRY-006 |
| AC-007 | Queries running during ingestion, snapshot creation, and expiration see a consistent local view with no duplicate records or inconsistent counts from storage maintenance. | QRY-008, STO-006 |
| AC-008 | An intact persistent volume reopens committed records after restart. Backup work resumes safely after interruption. | ING-002, STO-001, STO-003 |
| AC-009 | An interrupted snapshot or ambiguous upload leaves a verified backup eligible for restore. Retry reconciles the same snapshot identity without publishing a partial copy. | STO-002, STO-004, STO-005, STO-008 |
| AC-010 | During an R2 outage, local records remain queryable, backup failures report age when the current worker has a last verified capture, and capacity exhaustion produces retryable ingestion failures. A successful backup resumes after recovery. | ING-005, STO-003, STO-006, OPS-004, OPS-005, OPS-007 |
| AC-011 | With a missing file, startup restores and verifies the latest completed compressed snapshot before readiness. A prefix without a completed compressed snapshot permits first boot, including a prefix containing only uncompressed objects. An R2 error or failed verification leaves startup unready. With the file present, ordinary startup reopens it directly. | QRY-012, STO-009, STO-016 |
| AC-012 | Retention expiration, policy changes/removal, late events, future timestamps, missing timestamps, and client retries follow the explicitly chosen policies. If R2 lifecycle expiration is selected, document and verify its asynchronous object-age behavior and remote-rule disabling; removing configuration alone must not be reported as disabling expiration. | DAT-004, LIF-001, LIF-002, LIF-003, LIF-004, LIF-005 |
| AC-013 | Long-running or abandoned queries are cancelled or time out within their documented policy; search pages respect the result limit and concurrent query work respects its limit. | QRY-009, QRY-010, QRY-011, OPS-001, OPS-002, OPS-003 |
| AC-014 | Reserved; site authentication is outside v1. AC-022 verifies the current boundary. | WEB-004, WEB-005, WEB-006, WEB-007, WEB-008, WEB-009 |
| AC-015 | Telemetry containing HTML/script-like text is displayed as content, and log-to-trace navigation preserves useful investigation context. | WEB-001, WEB-002, WEB-003, WEB-010 |
| AC-016 | Storage failures and partial coverage are distinct from no matches. Backup outcomes, capture age as defined by STO-003, restore failure, and resource status are observable independently of intake. | WEB-011, QRY-010, STO-003, OPS-005, OPS-006, OPS-007 |
| AC-017 | A backup from the supported schema and runtime opens after restore, with upgrade and rollback behavior documented and exercised. | DAT-007, DEP-002 |
| AC-018 | The required CGO images run with a read-only root, mounted secrets and a persistent volume. The existing rolling-update path handles delayed graceful shutdown and overlapping replacement startup with one active DuckDB writer, bounded lock handling and readiness after recovery; ordinary shutdown closes DuckDB. Record actual release-image/tool revisions; releases of this or another application preserve storage configuration. The OTLP listener remains internal. | ING-007, DEP-001, DEP-002, DEP-004, DEP-005, DEP-006, DEP-007, DEP-008, DEP-009, DEP-010 |
| AC-019 | Expired records covered by a verified snapshot can be reclaimed. A late arrival after capture and files required by an active backup or restore are kept. Repeated cycles stay within the measured disk budget. | STO-006, STO-010, STO-011 |
| AC-020 | A representative week measures first-page, negative text search, and activity latency under ingestion, plus WAL, workspace, backup upload, and empty-volume restore costs. Record actual rates, body sizes, settings and limits. | ING-008, OPS-008 |
| AC-021 | Design/code review confirms retained queries run in local DuckDB, R2 stores verified, closed database snapshots, and the replacement can start without installing a remote query extension. The per-service build opt-in preserves the shared CGO default. | QRY-007, STO-012, DEP-001, DEP-003 |
| AC-022 | With no site credential/session config, a browser can open the service views and query data without a login flow. R2 and ingestion configuration remain independently enforced as documented. | WEB-012 |
| AC-023 | Add one HTTP-only, one gRPC-only, one dual-protocol, and one worker catalog entry. Each receives the appropriate ready-made views without panel/query authoring. Blank or duplicate IDs, missing transport lists, and unknown or duplicate protocols fail config validation. Supported uncatalogued telemetry is still retained and queryable. | CAT-001, CAT-002, CAT-003, CAT-004, CAT-005, CAT-006, WEB-013 |
| AC-024 | Real representative go-service metric fixtures populate the standard charts with correct units, histogram percentiles, rates, and non-success labels. Missing/zero/stale/partial data remain distinct. Chart data is bounded for long ranges. | QRY-013, WEB-014, WEB-016 |
| AC-025 | In Logs, apply a recent preset or open a saved time range, inspect a result, and find logs with its trace ID while keeping the exact time bounds and other filters. For chart and trace views, select a chart time window and instance/protocol, open logs, follow a trace ID, inspect a span, and return to related logs. Shared links reproduce the selection, and sampled traces are labelled accordingly. | QRY-001, QRY-014, WEB-003, WEB-015, WEB-016 |
| AC-026 | Source/dependency review and linked-binary measurements confirm the selected storage runtime path excludes the AWS Go SDKs. Against Floci, upload/download/list/HEAD/delete, multipart failures, cancellation, ambiguous completion, and checksum reconciliation meet the bounded-memory/recovery contract. Review the requests used by those paths against the documented R2 S3 API. | STO-013, STO-014, STO-015 |
| AC-027 | Full pages, partial views and visible error/status states render in English, German and Spanish from browser language preferences, including regional/weighted preferences and English fallback for unsupported or invalid preferences. Language/cache metadata matches the rendered language; telemetry and service identities remain unchanged. | WEB-001, WEB-017 |
| AC-028 | Startup fails when webhook signing configuration is missing. Deliver valid and invalid signed CloudEvents and CDEvents. Check missing time, absent data, changed extensions, and retries before and after restore. Verify source-scoped identity, rejection of conflicting content, the original JSON and receipt time, and expiration under the usual retention and verified-snapshot rules. | ING-009, ING-010 |
| AC-029 | Deliver jobs, builds and out-of-order deployments over HTTP. Filter Events by source, type, subject, ID, service and environment, page across equal occurrence times without repeats, and verify activity counts include all matches. Select a bucket with the same filters, inspect a deployment and follow both investigation links with exact bounds and the event's service. Verify retention coverage and distinct empty and unavailable results. | QRY-015, WEB-020 |

## 14. Pilot readiness

Before enabling a pilot application, verify its exporter configuration and
network access, and size the persistent and staging volumes from representative
payloads. Use the acceptance scenarios above to confirm the supported platform,
retained queries, one-writer handoff, and recovery from a verified snapshot.
Record the actual limits, workload, recovery time and verified capture age.
Production throughput and query latency remain workload-dependent.
[Local workload measurements](operations.md#-combined-workload-sizing)
