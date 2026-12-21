# Accepted design for telemetry

The top-level `services` array contains typed entries defined in
[internal/services](../../../internal/services). The `id` field supplies the exact
OpenTelemetry service name in the Logs and Traces dropdowns. Both pages use
the same list. Seed the development configuration from repositories with a
root `.cd` file.
**All services** includes telemetry from any source.
Each entry declares its Metrics server panels in `transports`. Use an empty
list for workers.
Metrics, Logs and Traces list services in configuration order. Metrics defaults
to the first entry in that list.
[Catalog configuration](../../configuration.md#-service-catalog)

Load uPlot on Metrics from jsDelivr using the same pinned asset and
integrity pattern as htmx. Keep full-page queries and bucket navigation available
when the CDN is unavailable. After the shared search controls, group HTTP and
gRPC server panels under Inbound. Group HTTP client, gRPC client, SQL and Redis
under Outbound. Give Inbound, Outbound and System peer section headings.
Let operators collapse each section independently to focus on the others. Put
Go runtime, Filesystem and Host in System, after the request sections.
Show each outbound panel when the selected range contains its metrics,
including for services without server transports.
Honor the service, instance and time selection for all charts. Apply the Protocol
control to Inbound. Use the same [chart order](../../queries.md#-view-service-metrics-in-the-browser)
in each group. Name the first and last charts for the requests, calls or
operations they measure so operators can distinguish failures per minute from
**Error share**. Use the existing bucketed rates and histograms. Show a
percentage only with positive traffic and complete outcome coverage. Show
recorded failures per minute even with partial coverage and mark it as partial.
On the six request and operation panels, count each series from its first
observed bucket. A retained reading before the range makes the series expected
from the first bucket. This keeps a new series from hiding earlier percentages
while preserving gaps in established series. Expect each identified worker's
series through the last bucket containing any metric from that worker in the
selection. A missing status alone cannot establish that the worker stopped.
Use the same observations as the instance picker so a rollout needs no
timeout or deployment event. A worker that stops exporting entirely looks
like a retired worker until another reading arrives. Keep expecting anonymous
series through the end of the range.
Separate HTTP 4xx and 5xx for inbound HTTP, include recorded transport failures
for outbound HTTP, and use non-OK statuses for gRPC. Include command and pipeline
observations in Redis, with missing keys treated as successful. Add a visible pool row beneath the operation charts inside each reporting SQL or Redis panel.
Include Open connections with total, idle and in-use readings, Connection waits,
Average wait, and either SQL Pool utilization or Redis Pool timeouts. Match
readings by reporter and pool before calculating ratios. Combine mean waits
using the paired rates of elapsed wait time and wait events. Show the highest
SQL utilization among pools with a positive limit. Query numeric pool metrics
within the dashboard read transaction and reduce stable counters to bucket
endpoints before sending them to the renderer.
If only pool metrics are reported, keep all four request charts visible
with gaps. Show **No samples** when a bucket is hovered or focused.

Use OpenTelemetry semantic conventions `v1.45.0` for Einblick's direct imports,
with `v1.24.0` for the Redis connection metric names emitted by the pinned
`redisotel` instrumentation.

Use the same Instance ID picker on Metrics, Logs and Traces. Populate it from
the current signal's retained metric points, log records or spans for the
applied service and interval, newest reporter first. On Logs and Traces,
**All services** includes reporters across services. Include every reporting
ID regardless of pagination or other search filters. Support exact entry and
server-rendered links. Selecting or clearing an ID preserves the applied
interval and other filters and starts at the first page.

Search Metrics by exact `service.instance.id` within a service. List a shared
ID once and include every matching worker when selected. For chart calculations
and request coverage, distinguish workers with the same ID by their optional
`service.namespace`. Treat a missing namespace as empty.

Show memory, goroutines, allocation rate and garbage collection pause p95 under Go runtime.
Use heap allocation throughput as the fourth chart when the selection contains
no pause histograms. The service overview takes the highest per-instance
memory, goroutine count and GC pause p95 in each bucket. Sum allocation rates
and throughput after calculating them per instance. Include all matching
instances in the overview.
Show Filesystem when the selection contains mount readings from go-service’s
Linux collector. Read utilization, available space, space consumption rate and total
capacity, with one legend entry per mount path across the selected instances.
Choose one instance and device per path and bucket using the newest reading.
Use its latest capacity and usage samples. Calculate utilization from used
and available readings from the same usage sample and keep a gap when the
pair is unavailable. The exact instance filter lets the operator isolate
volumes mounted at the same path by separate pods. Include all paths with
capacity, used-space or free-space observations. Calculate consumption from
successive available-space samples with the same reporter, device and capacity.
Show Host when the selected range has host instrumentation. Calculate process
CPU, host CPU outside idle, available host memory, and receive and transmit
network rates per reporter. The overview takes the highest CPU and network
rates and the lowest available memory per bucket.

The dashboard includes these mount paths and reporting instance IDs independently
of the `queries.max_results` pagination limit. Chart memory grows with the
number of mounts. Service-wide ID discovery shares the chart query deadline,
including when one instance is selected.

Read service-wide deployments, reporting instance IDs and measurements in
one admission and transaction, with one deadline and retention cutoff.
Include every deployment in the retained chart interval regardless of the
selected instance or pagination. Render each deployment description once and
reference it from every chart. Keep one row of badges per plot. Group them
by available space. Pair each action icon with its own count, including
single events. Inspect each event separately, even when timestamps coincide.
Draw a synchronized guide only for the individual event under inspection.

Use the same UTC minute boundaries for a one-hour range in Metrics, Logs,
Traces, Events and the metric series API so operators can follow short spikes
across signals. Allow 61 buckets when the first and last minutes are partial.
Keep the 60-bucket limit for longer ranges.

Display every time-based rate per minute across Inbound, Outbound and System,
including filesystem consumption and byte throughput. Keep query API rates
per second and convert readings at the dashboard. Use compact axis labels and
localized decimals for bucket readings. Show nonzero magnitudes below 0.001
and values beyond the whole-count display range with signed numeric bounds.
Put the unit beside each chart title and after numeric readings.
Use the shared tooltip on section, panel and chart headings to explain the
scope, measures and patterns worth investigating. Highlight p95 in Duration.
Show p50, p95 and p99 by default. Let operators hide individual lines on each
interactive Duration chart so a long tail does not obscure typical duration.
Rescale the vertical axis to the visible lines and restore all three when the
last line is toggled off. Keep all readings available in the bucket popup.
Align the tops of plots in each row and keep their height consistent across
refreshes. Show four request charts per row at wide widths, wrapping into pairs
or a single column as space narrows. Place the filesystem mount legend below
its plots. The HTML fallback carries the same bucket controls. Show numeric
readings and coverage in the popup when hovering over or focusing a bucket.
Leave empty buckets as gaps, including the newest bucket in a rolling range.
On hover or keyboard focus,
show **No samples** once with the bucket's exact interval. When the entire
selection has no dashboard readings after a successful query, show **No metrics
for this service and time range.** once beneath the filters and omit the chart grid.
Render the applied filters and charts together when opening Metrics.
Without JavaScript, **Search** requests the full dashboard. A full-page query
deadline returns HTTP 503 with the dashboard controls and selected filters,
a red **Query timed out** pill beside the heading, and empty plots for the
selected inbound transports and Go runtime. Show the requested axis endpoints
on those plots. Build interactive buckets only after a completed query.
Outbound, Filesystem and Host panels depend on observations returned by a successful query.
An in-page timeout shows the pill and keeps the current charts visible.
Use **Search** to try again.
Keep the current charts visible during Search and update compatible plots in
place when the results arrive. Reserve the same chart height for the
HTML chart and the interactive plot so loading uPlot leaves the dashboard in
place. Hide fallback bars while the interactive charts initialize to avoid
flashing bars before the lines appear. Show the HTML charts when JavaScript
is disabled or the chart scripts fail to load.
[Metrics template](../../../internal/site/metrics/view/metrics.tmpl)

Einblick code uses [`Log`](../../../internal/telemetry/logger) with the
go-service message and attribute API. Require `telemetry.logger.kind: otlp`
and point the logger at the local gRPC listener. Production can target
`localhost:9090`. Set `telemetry.logger.headers.log-origin` to the running
service name. Use go-service's diagnostic logger for stdout and give the shared
framework that same stdout output. Mirror application events to OTLP.
Preserve go-service's independent stdout error handler for exporter failures.
Direct callers and the server use `logger.NewLogger`.
Go-service registers cleanup for the exporter on Einblick's lifecycle. The
stdout copy remains available when startup, storage or listener shutdown
prevents OTLP delivery.

Incoming telemetry payloads stay out of stdout. Configure `trace-origin` for
traces and `metrics-origin` for metrics with the service name.
Apply the go-service request telemetry exclusion in a shared gRPC tap for
each matching export method and header, including its DuckDB writes. The logger
writes excluded requests to stdout and ends the export path even when the write
fails. Use standard gRPC and DuckDB instrumentation for unmarked client exports. The internal OTLP
listener trusts callers to reserve the origin headers for Einblick's own
batches.
The shared gRPC module supplies the tap to the server module.
[Module registration](../../../internal/transport/grpc/module.go)

The development profile sends cumulative metrics to its own listener every
second. We accept that distinct HTTP authorities in local test traffic can
produce histogram series that recur in subsequent batches.

Pass the go-service health lifecycle context through to the DuckDB check.
Shared SQL instrumentation skips spans and operation metrics for startup and
scheduled probes and for marked self-export writes. Pool statistics and
operation metrics for ordinary database work remain available.

Record SQL text and raw driver exceptions in DuckDB spans to diagnose local
database failures. Einblick accepts that these spans can include local paths
and bound telemetry values.

Record startup schema checks and migrations under one `sql.duckdb.migrate` root
span in the `github.com/alexfalkowski/einblick/duckdb/migrate` instrumentation scope. Pass its
context to Goose so the DuckDB spans appear in the same waterfall.

Record each snapshot publication pass under one `sql.duckdb.backup` root span
in the `github.com/alexfalkowski/einblick/duckdb/backup` instrumentation scope.
Compose the backup tracer in `NewPublisher` and pass the span context through
publication so the DuckDB operations and backup diagnostics share a trace.

OTLP receivers share [gRPC export failure mapping](../../../internal/transport/grpc)
for cancellation, deadlines and retryable local writes. Each receiver owns
validation and partial-success responses for its signal.

Einblick reports rejected input in the OTLP response. Senders use their
exporter diagnostics to monitor rejections and correct subsequent exports.
[OTLP responses](../../ingestion.md#-responses)

## Shared telemetry headers

Reuse resource and instrumentation scope headers within each signal. Compare
the full stored Protobuf JSON after removing insignificant whitespace. Keep
attribute order, types and schema URLs intact. Match a scope only under its
resource and a metric descriptor only under its scope. Keep different
descriptions and metadata even when readings belong to the same stream.

Each signal repository allows simultaneous exports. Two first writers can
create equivalent headers before either commits. Subsequent writes reuse a
matching row. Expiration takes exclusive access for that signal before its
deletion transaction starts, so it sees committed references and cannot
delete a header between lookup and commit. Delete unreferenced rows from
child to parent in the same transaction. Reads and the other signals remain
independent of this lock.

## Trace ingestion

Use span start as event time and keep exact start, end and receipt nanoseconds.
Accept valid late and future spans without an additional cutoff. Reject missing
timestamps and an end before the start. Preserve the pinned OTLP span, events,
links and resource and scope context. A span can arrive before its parent.

Trace tables expose the service and instance, scope name, span and parent IDs,
operation, kind and status in columns for filtering and assembly. Duration is
derived from the stored start and end nanoseconds. Store kind and status code
as signed Protobuf enum numbers. Keep the remaining fields in binary
Protobuf, including the status message and its presence. This preserves the
difference between an absent status and an explicit empty status. Resource
and scope headers use Protobuf JSON.

Resolve the retained resource and scope IDs in the batch identity lookup.
Read one retained span body at a time. Trace lookup and replay reconstruct
the same OTLP span from the columns and binary payload.

Identify a span by trace ID and span ID. An identical replay succeeds while
the span is retained, including after restore. Changed content for the same
identity is rejected, and the original stays in place. Commit accepted spans
before sending partial success for a mixed export. An expired identity can be
accepted again.

## Metric ingestion

Use native DuckDB columns for timestamps, flags, integer and floating-point
readings and histogram counts. A null in both value columns preserves an
absent number. Store typed point attributes as Protobuf JSON and recorded
histogram bounds and bucket counts together as JSON. Series and dashboard
queries can read these columns without loading the binary Protobuf payload.

Keep the remaining fields in that payload for replay, including exemplars,
optional histogram statistics and any buckets on stale markers. A gauge uses
zero for the start in its primary key. Keep its original start in the payload
so a changed start still conflicts with the retained reading.

Look up distinct point identities and insert new points in sets within one
DuckDB transaction per export. Collect the distinct headers of new points
and resolve all three levels in a single lookup. Link children to their
parents by batch position during lookup. Allocate IDs from the existing
sequence for new rows and insert only missing headers in one batch per
table. Use request order to choose the first valid point for an absent
identity.
Compare later copies with that point or the already retained original. The
bulk lookup returns only the positions of retained identities. Reuse one
prepared statement per export to read one retained point at a time. Compare
all copies for that identity before reading the next point. This costs one
query per retained identity and bounds the content held by the driver and
replay comparison. If a concurrent transaction wins the primary-key race,
return the shared retryable write failure. The next export classifies its
points against the committed data.

## Pre-release query API

Use go-service's opaque token verification for HTTP API queries. Keep gRPC
internal for queries and OTLP ingestion. Browser routes remain accessible
without a query token. Deployment events retain webhook verification.
[API authentication](../../configuration.md#-query-api-authentication)

Until the query API goes live, refine the protobuf contract directly. Update
the Go and Ruby bindings and in-repository callers together. Superseded fields
and their compatibility paths can be removed.

Number fields consecutively in declaration order during pre-release design.
Put time bounds before selectors and calculations, and pagination last. Start
each versioned service response with `meta` at field 1, followed by the results.
Regenerate binary clients against the current schema when field numbers change.

## Metric series queries

Discover retained OTLP instruments through `ListMetrics` and calculate time
buckets for one of them through `QueryMetrics`. Both operations use the
versioned gRPC and HTTP RPC service and paginate their results. Return typed
OTLP context for each series and allow callers to request a combined result.
Metrics decides which instruments to use and how to display the results.
The Metrics dashboard projects typed numbers, flags and histogram buckets
from retained points. Read outcome attributes once per stream and run the
same interval, lookback and histogram calculations over the projected readings.
Each bucket uses an enum to distinguish missing, observed, partial, unavailable
and explicitly stale values. [Metric series queries](../../queries.md#-query-metric-series-through-the-api)

## Trace search and lookup

Apply service, operation, minimum duration and exact OTLP status filters to the same span.
The query API shows the latest matching span for each trace. The browser
searches only root spans and shows the latest matching root per trace.
Duration and status describe the span shown. An omitted status matches any
status, while explicit UNSET selects spans with an unset status. Use protobuf
Duration for the inclusive minimum duration and the elapsed duration in
summaries. The browser accepts Go
duration expressions such as `250ms`. Keep the submitted duration in the form
and use its canonical Go spelling in generated links.
Look up a trace using only its ID. Return all retained spans across services
in one response. Group spans by OTLP resource and instrumentation scope,
including the schema URL at each level. Order spans by start time within each
scope. The drawer shows one chronological waterfall across sources and shares
source details and one related-logs action across span selections.
Each waterfall row adds depth and bar geometry to the original span details.
The drawer and the plain HTML links identify shared source sections by their anchors.
Time bounds and pagination belong to search.
Return the parent state for every span. Distinguish a root span, a retained
parent anywhere in the trace, and a referenced parent missing at lookup time.
Storage classifies that state in the lookup snapshot and returns chronological
spans with shared, read-only OTLP resource and scope headers. The API groups
those spans by source, and the drawer consumes them in timeline order.

Use the same picker interaction for Operation and Instance ID. To let operators
switch operations without paging through results, suggest distinct nonempty
root span names for the applied service, instance, protocol and retained interval.
Keep the suggestions independent of operation, status, minimum duration and
pagination. Only the suggestions use substring matching. The search still
matches the exact name and sampling can omit operations.

Count each matching trace once in Trace activity, using its latest matching
root span's start. Refresh the first result page and chart together from one local
snapshot. Keep the chart as the operator pages through results.
The browser's trace filter package prepares controls and links for a completed
query or a full-page timeout. The trace row package prepares the search table
and waterfall from repository results.
[Trace query behavior](../../queries.md#-search-and-look-up-traces) ·
[Browser filters](../../../internal/site/traces/internal/filter) ·
[Trace rows and waterfall](../../../internal/site/traces/internal/row)

## Confirmed deployments

Use the go-service CloudEvents receiver for internal `POST /events`.
Since v3.55.0, go-service requires a webhook verifier to mount the route.
Einblick propagates the registration error at startup when webhook signing is
missing.
Use the [CDEvents Go SDK](https://github.com/cdevents/sdk-go) to decode and
validate events in the `dev.cdevents.` and `dev.cdeventsx.` namespaces.
Use the pinned SDK's `v05.SpecVersion` as the accepted CDEvents spec version.

Keep CDEvents decoding and schema validation in the SDK. Einblick checks the
envelope agreement and timestamp range before projecting deployment fields. A second
schema check in Einblick would duplicate the SDK's work and could diverge as
the specification evolves.

We accept two limitations in the CDEvents Go SDK v0.5.1. It validates the
re-encoded event, so it can accept `specVersion` in place of `specversion`.
A null element in `context.links` can panic during decoding and go-service
returns HTTP 500.
Pursue fixes upstream in the SDK and revisit these cases when upgrading it.

We also accept two availability risks in the
[CloudEvents Go SDK](https://github.com/cloudevents/sdk-go) v2.16.2 used by
go-service v3.54.0. After signature verification, a malformed CloudEvents
envelope can cause an unrecovered panic that terminates Einblick. A cancelled
or timed-out delivery can leave an HTTP handler blocked indefinitely and
stall later deliveries. Both failures occur before Einblick's event
callback runs. Leave the fixes upstream and keep using the shared receiver
without local workarounds. Revisit both risks when upgrading go-service or
the CloudEvents SDK.

Store structured JSON CloudEvents 1.0 in one DuckDB table. Keep source, ID,
type, subject, versions, data schema, content type and timestamps in columns
so the Events view can filter and count rows without reading JSON. Preserve
extensions and optional JSON data separately. For plain CloudEvents without
a timestamp, mark the first receipt as the occurrence time and preserve it
on retry. Source and ID identify a retained event. Compare producer attributes,
extensions and data on replay. Use the existing telemetry retention window
and verified snapshot coverage.

Infraops owns rollout confirmation and supplies the exact OpenTelemetry service
name as the CDEvents subject ID for service deployments, upgrades and rollbacks.
Only these events populate service, environment and artifact columns. This
keeps unrelated events out of service-specific Metrics badges.
[Deployment intake](../../ingestion.md#-confirmed-deployments)

The [Events drawer](../../queries.md#-browse-deployment-history-in-the-browser)
offers Logs, Traces and Metrics links only for deployments, using the event's
service and exact search bounds.
Omit the Events environment filter from all three links. Omit Open Metrics
for services outside the catalog because they have no dashboard.
