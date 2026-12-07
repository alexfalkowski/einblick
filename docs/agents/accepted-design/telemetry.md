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
under Outbound. Give Inbound, Outbound and System peer section headings. Put
Go runtime and Filesystem in System, after the request sections.
Show each outbound panel when the selected range contains its metrics,
including for services without server transports.
Honor the service, instance and time selection for all charts. Apply the Protocol
control to Inbound. Order the request groups as Rate, Errors, Duration and Failure
volume. Use the existing bucketed rates and histograms for all four charts. Errors
shows a percentage only with positive traffic and complete outcome coverage.
Failure volume shows recorded failures per second and identifies partial coverage.
Separate HTTP 4xx and 5xx for inbound HTTP, include recorded transport failures
for outbound HTTP, and use non-OK statuses for gRPC. Include command and pipeline
observations in Redis, with missing keys treated as successful. Show open
connections for SQL and Redis in a Connection pool disclosure when reported.
If only connection counts are reported, keep all four request charts visible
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

Search Metrics by exact `service.instance.id` within a service. Show memory,
goroutines, allocation rate, and the garbage collector's heap goal under Go
runtime. Feature memory and goroutines, and put allocation rate and heap goal
under Runtime details. Default to Service overview with one series per chart. For each
bucket, take the highest reported per-instance memory, goroutine count and
heap goal, and sum allocation rates after calculating them per instance.
Include all matching instances in the overview. Go runtime shows
one series when an instance is selected. Show readings on bucket hover or
focus and explain both kinds of readings in chart heading tooltips.
Show Filesystem when the selection contains mount readings from go-service’s
Linux collector. Read utilization, available space, used space and total
capacity, with one legend entry per mount path across the selected instances.
Choose one instance and device per path and bucket using the newest reading.
Use its latest capacity and usage samples. Calculate utilization from used
and available readings from the same usage sample and keep a gap when the
pair is unavailable. The exact instance filter lets the operator isolate
volumes mounted at the same path by separate pods. Include all paths with
capacity, used-space or free-space observations. Feature utilization and
available space in the System grid. Put used space and capacity under Filesystem details.

The dashboard includes these mount paths and reporting instance IDs independently
of the `queries.max_results` pagination limit. Chart memory grows with the
number of mounts. Service-wide ID discovery shares the chart query deadline,
including when one instance is selected.

Put the unit beside each chart title and after numeric readings. Use the shared
tooltip on chart headings to explain what each chart measures and what to look
for. Highlight p95 in Duration. Show the most recent available featured reading,
with its timestamp when it comes from an earlier bucket. Align four charts per
row at wide widths and wrap them into pairs when space is limited. Create uPlot
instances for disclosure charts only while their disclosure is open. The HTML
fallback carries the same bucket controls. Show numeric readings in a popup when hovering
over or focusing a bucket on any Metrics chart. Leave empty buckets as gaps,
including the newest bucket in a rolling range. On hover or keyboard focus,
show **No samples** once with the bucket's exact interval. When the entire
selection has no dashboard readings, show **No metrics for this service and
time range.** once beneath the filters and omit the chart grid.
Mark a partial featured reading with a pill next to the chart title and give it a short
tooltip. Show the inspected bucket’s or mount’s coverage inside its popup.
Keep the current charts visible during Search and update compatible
plots in place when the results arrive. Reserve the same chart height for the
HTML chart and the interactive plot so loading uPlot leaves the dashboard in
place.
[Metrics template](../../../internal/site/metrics/view/metrics.tmpl)

Einblick code uses [its internal logger package](../../../internal/telemetry/logger).
It preserves the go-service message and attribute API and owns the dependency
on go-service's logger. Use `slog.NewMultiHandler` to write application events
to stdout and send a best-effort copy to the destination in `telemetry.logger`
when that configuration selects OTLP. A configured stdout format needs one
handler. Omitting `telemetry.logger` disables the application logger. Use the
existing kind, protocol and endpoint settings. Production can target its own
gRPC listener on `localhost:9090`.

Use go-service's diagnostic logger as the stdout output in OTLP mode. Give the
shared framework logger that stdout output. The repository decorator uses one
logger for writes, reads and expiration. Ingestion and queries use `Diagnose`
to keep request metadata in pod logs, prevent recursive exports and keep query
traffic from generating retained logs. Backup, restore and expiration use
`Report` for outcomes suitable for retention.
Preserve go-service's independent stdout error handler for exporter failures.
Direct callers and the server use `logger.NewLogger`.
Go-service registers cleanup for the exporter on Einblick's lifecycle. The
stdout copy remains available when startup, storage or listener shutdown
prevents OTLP delivery.

Incoming telemetry payloads stay out of stdout.
The trace and metrics exporters can target Einblick's own gRPC listener. Set
`trace-origin` for traces and `metrics-origin` for metrics to the service name.
Apply the go-service request telemetry exclusion in a shared gRPC tap for
each matching export method and header, including its DuckDB writes. Use
standard gRPC and DuckDB instrumentation for unmarked client exports.
The internal OTLP listener trusts its callers to reserve these headers for
Einblick's own batches. A matching service name is sufficient to exclude the
request, even when the corresponding local exporter is disabled.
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
span in the `github.com/pressly/goose/v3/sql` instrumentation scope. Pass its
context to Goose so the DuckDB spans appear in the same waterfall.

Record each snapshot publication pass under one `sql.duckdb.backup` root span.
Compose the backup tracer in `NewPublisher` and pass the span context through
publication so the DuckDB operations and backup diagnostics share a trace.

OTLP receivers share [gRPC export failure mapping](../../../internal/transport/grpc)
for cancellation, deadlines and retryable local writes. Each receiver owns
validation and partial-success responses for its signal.

Einblick reports rejected input in the OTLP response. Senders use their
exporter diagnostics to monitor rejections and correct subsequent exports.
[OTLP responses](../../ingestion.md#-responses)

## Trace ingestion

Use span start as event time and keep exact start, end and receipt nanoseconds.
Accept valid late and future spans without an additional cutoff. Reject missing
timestamps and an end before the start. Preserve the pinned OTLP span, events,
links and resource and scope context. A span can arrive before its parent.

Trace tables expose the service and instance, scope name, span and parent IDs,
operation, kind and status in columns for filtering and assembly. Duration is
derived from the stored start and end nanoseconds. Protobuf JSON retains the
complete span, resource and scope for display and other attribute filters.

Identify a span by trace ID and span ID. An identical replay succeeds while
the span is retained, including after restore. Changed content for the same
identity is rejected, and the original stays in place. Commit accepted spans
before sending partial success for a mixed export. An expired identity can be
accepted again.

## Metric ingestion

Look up distinct point identities and insert new points in sets within one
DuckDB transaction per export. Keep the existing schema and batch resource,
scope and descriptor headers in one insert per table for groups with new
points. Allocate header IDs from the existing sequence and use them to link
each child to its parent. Use request order to choose the first valid point
for an absent identity. Compare later copies with that point or the already
retained original. The bulk lookup returns only the positions of retained
identities. Read one retained body at a time and compare all request copies
for that identity before reading the next body. This costs
one additional query per retained identity and bounds the stored content held
by the driver and replay comparison. If a concurrent transaction wins the
primary-key race, return the shared retryable write failure. The next export
classifies its points against the committed data.

## Pre-release query API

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
Count each matching trace once in Trace activity, using its latest matching
root span's start. Refresh the first result page and chart together from one local
snapshot. Keep the chart as the operator pages through results.
[Trace query behavior](../../queries.md#-search-and-look-up-traces)
