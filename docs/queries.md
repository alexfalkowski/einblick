# 🔎 Telemetry queries

[← Back to README](../README.md)

## 📈 View service metrics in the browser

Open `/metrics`, choose a **Service** and time range, and select **Search**.
Enter the exact OpenTelemetry `service.instance.id` to see only that instance's
readings. Leave **Instance ID** blank to view the service across instances.
Set monitored server transports in the [service catalog](configuration.md#-service-catalog).
Each enabled protocol has a panel showing latency in milliseconds, traffic and non-success
rates in requests per second, and the p99/p50 latency spread as a queueing
proxy. HTTP shows 4xx and 5xx rates. gRPC shows the non-OK rate. The **Go runtime**
panel shows memory used, goroutine count, heap allocations per second, and the
garbage collector's target heap size in MiB. Each runtime chart shows one line
per instance, with matching colors across all four charts.
Hover over an instance in the shared legend or focus it with the keyboard to
highlight its lines. Bucket labels use the instance number from the legend.
The legend and readout abbreviate long instance IDs. Hover
over the legend entry for the full ID used in **Instance ID** search.

**SQL** and **Redis** appear when the selected service, instance and time range
contain matching client metrics. Each panel shows latency, operations per
second, errors per second, and open connections. SQL counts instrumented driver
operations. Redis counts command and pipeline calls, classifies a missing key
as a normal outcome, and adds idle and in-use connections across the selected
pools. Both panels use the same search and refresh controls. The dashboard
uses cumulative sums for runtime and Redis connection levels.
SQL operations grouped by OpenTelemetry as overflow still contribute traffic
and latency. Their error outcomes are unknown, so an error rate can have partial
or unavailable coverage.

Einblick pools compatible server duration histograms across the selected
instances before estimating percentiles. It converts cumulative observations
to interval contributions within each stream and uses each stream's elapsed
time for rates. A duration in the first histogram bucket has a known lower bound
of zero. An idle instance contributes no observations to pooled latency.
A **Partial** pill beside the chart title marks a usable reading
with incomplete data for its bucket. Hover over the pill for its explanation.
Coverage messages identify stale or unusable values. A value of zero is
displayed as `0`. A percentile requires a usable distribution, and latency
spread also requires a positive median.

Use a time preset or enter a Custom interval. Hover over a line chart to read
the time and values above the plot. For Go runtime, move the pointer to a line
to read that instance. Missing samples leave gaps in the chart. Hover over a
gap to inspect that bucket. The headline shows the final bucket in the selected
range. It reads **No samples** when the range ends in a gap.
Drag to open a smaller range. Click a bucket or use
the arrow keys and Enter to open that bucket's exact range. Logs and
Traces open on the same service and applied time range. Metrics loads up to
60 UTC-aligned buckets per chart and uses the local query result limit for
the number of runtime instances it displays.

**Auto-refresh** starts at **Off**. Choose **5s**, **10s**, or **15s** to update
all metric panels for the applied filters. Updates wait while another
search is running, focus is inside the results, or you are editing Custom
dates. Apply your date edits with **Search** to resume updates for that interval.
If a search fails, use **Try again** to retry it and resume updates.

## 📊 Query metric series through the API

Use `einblick.v1.Service/ListMetrics` to discover instruments with retained
points. Both metric methods are available over gRPC and HTTP RPC. Supply an
exact `service` or `service_instance_id` to limit discovery. An omitted filter
includes all values, including services absent from the browser's dropdowns.

```sh
curl --fail http://localhost:11000/einblick.v1.Service/ListMetrics \
  -H 'Content-Type: application/pbjson' -H 'Accept: application/pbjson' \
  --data '{"service":"standort","pageSize":20}'
```

Copy a descriptor from `metrics` into the `metric` field of
`einblick.v1.Service/QueryMetrics`. It identifies the exact OTLP service,
instrumentation scope name and version, metric name, unit, kind, temporality,
and monotonicity. Use the retained timestamps for the service you selected.
This example queries a custom gauge named `queue.depth`.

```sh
curl --fail http://localhost:11000/einblick.v1.Service/QueryMetrics \
  -H 'Content-Type: application/pbjson' -H 'Accept: application/pbjson' \
  --data '{
    "metric": {
      "service": "standort",
      "scopeName": "example.jobs",
      "scopeVersion": "1.0",
      "name": "queue.depth",
      "unit": "{job}",
      "kind": "METRIC_KIND_GAUGE"
    },
    "startTime": "2026-12-03T05:00:00Z",
    "endTime": "2026-12-03T05:15:00Z",
    "calculation": "METRIC_CALCULATION_LAST_VALUE"
  }'
```

| Calculation | Supported instruments | Result |
| --- | --- | --- |
| `METRIC_CALCULATION_LAST_VALUE` | Gauges and sums | Latest observation in each bucket, in the instrument's unit. An OTLP integer uses exact `int_value`. |
| `METRIC_CALCULATION_RATE` | Monotonic sums and histograms | Sum increase per second, or histogram observations per second in `1/s`. |
| `METRIC_CALCULATION_PERCENTILES` | Explicit histograms | p50, p95 and p99 in the instrument's unit. |

The response normally contains one `time_series` per resource, scope and set
of point attributes. The original OTLP headers and typed point attributes
let clients label and compare series. Use `service_instance_id` to select
one instance, or `METRIC_GROUPING_COMBINED` to combine matching series.
Combining adds calculated rates or latest values, and merges compatible
histogram buckets before calculating percentiles. Combined numeric values
are doubles. For latency spread, callers can divide p99 by p50 when both
are available and p50 is positive.

Both operations return a `next_page_token` when more results remain. Keep
the same request filters and calculations on later pages. You can change
`page_size`. Zero selects the configured maximum, and larger sizes are capped.
Each series has up to 60 chronological UTC-aligned buckets. Queries assign an
interval to the bucket containing its collection time and can use a retained
predecessor before the requested start. Percentile interpolation uses finite
buckets and omits estimates in open-ended buckets. Incompatible histogram
layouts make the combined distribution unavailable.

`COVERAGE_OBSERVED` includes recorded zero values. `COVERAGE_NO_DATA` identifies
gaps, and `COVERAGE_STALE` identifies explicit OTLP no-recorded-value markers.
`COVERAGE_PARTIAL` identifies usable values with known omissions. For example,
if two delta intervals in a bucket have a gap between them, its rate uses
the observed time and its percentiles use the recorded histogram counts.
The same rule applies when a cumulative stream resets after a gap. In a
combined bucket, missing contributions from a selected series make a usable
result partial. A delta histogram can supply percentiles without a start
timestamp. Its rate requires a known duration. A reported zero count adds
no observations to a combined distribution.
`COVERAGE_UNAVAILABLE` identifies observations without a usable result.
Invalid instrument or calculation combinations return HTTP 400 or gRPC
`InvalidArgument`. An overlapping range reports `effective_start_time`.
A wholly expired range returns HTTP 410 or gRPC `OutOfRange`. Metric reads
share the local query admission and deadline with logs and traces.
[Query limits](configuration.md#-local-telemetry-queries)

## 🖥️ Investigate logs in the browser

Open `http://localhost:11000/logs` with the development configuration.
The page follows your device or browser’s light or dark appearance setting.
Change that setting to switch themes while the page is open.

The page opens on the last hour, capped by the configured query range. Choose a
configured **Service**, use **Search messages**, enter a hexadecimal **Trace ID**,
or select a severity to narrow the results. **All services** includes unnamed
services. A severity choice matches one exact level (Debug, Info, Warn, Error, or Fatal), while
**All severities** includes every level. Matching message text is highlighted.

| Goal | Action |
| --- | --- |
| Search up to now | Choose a time preset. To apply filter edits, select **Search** or press Enter. A recent window advances to now each time you search or reload its URL. |
| Search between dates | Select **Custom**, enter the dates and times in the browser time zone shown beside **Custom**, then select **Search**. Share the address bar link to reopen the same interval on page one in any time zone. |
| Explore a narrower range | **Log activity** groups matches in UTC-aligned buckets and labels them in your browser time zone. Hover over the bucket-size badge or focus it with Tab for an explanation. Hover over a bar for its rounded range and count. Drag across the bars to search their exact interval. With the keyboard, Tab to the bars, move with Left or Right, extend with Shift, and press Enter to search. |
| Automatically refresh | Select **5s**, **10s**, or **15s** under **Auto-refresh**. Each refresh updates the rows, chart, and count together for the applied filters and time range in the address bar. The page and table keep their scroll positions. Updates wait while a query is running, focus is in the chart or results, you are editing Custom dates, or log details are open. A failed manual search also pauses updates until a search succeeds. Choose **Off** to stop timed updates. The control starts at **Off** on a full page load. |
| Keep the exact interval | Choose **Next page**, clear the message search with **×** or **Clear search**, or search from an absolute-range bookmark. Clearing or paging retains the preset for the next **Search**. |
| Share or revisit a query | Copy the address bar URL, such as `/logs?window=15m`. Reloading or sharing it opens the first page for that duration up to now, even when you're viewing a later page. Use Back for the previous query or **Reset** to clear the filters and return to the latest window. |
| Inspect a log | Select a row or focus its message and press Enter. Use Escape or Close to return to it. On wide screens you can also click the backdrop. |
| Follow a trace ID | Open **Timing and IDs** and choose **Open trace** to view all retained spans for the ID. **Find related logs** adds the trace ID to the current log filters. |

The page offers **15m**, **1h**, **24h**, **3d**, and **7d**
as allowed by the configured query range and local retention. Below 15
minutes, **Recent** uses the allowed duration. The Custom picker allows
dates from the local retention cutoff. Chart selections and saved links
keep their exact dates. An overlapping search shows the effective coverage
start. Opening a wholly expired range shows an expiration message.
[Query limits](configuration.md#-local-telemetry-queries)

The picker rejects times skipped by a clock change. For a newly entered time
that occurs twice, it uses the earlier occurrence. Reopening and submitting a
saved range with its fields unchanged preserves the exact saved bounds.
Without JavaScript, displayed timestamps and any visible date fields use UTC.

A bookmark with `start_time` and `end_time` in RFC 3339, for example
`/logs?start_time=2026-11-19T11:00:00Z&end_time=2026-11-19T11:15:00Z`,
opens that fixed interval in **Custom**. Reload and Auto-refresh preserve the
same dates. Paging a rolling search retains its applied bounds and its preset
for the next search.

Search and Auto-refresh replace the rows and chart together. The count
includes all matches in the same database snapshot and retained range as the
rows. **Partial range** appears when local retention trims the search. Hover
over the last chart tick or focus it with Tab to see the full end timestamp
and time zone. Paging keeps the chart and count.

When you first open Logs, the chart shows **Updating count…** while activity
loads for the displayed rows. If it fails, those rows remain available and the
chart shows **Match count unavailable** and a **Retry** action.

The **Custom** time-zone pill and the last chart tick use your browser’s
time-zone city. Chart and table tooltips show the city and the UTC offset for
the timestamp, for example **Berlin (UTC+01:00)** in winter. A chart range shows
both offsets if they differ. The table shows browser-local time to the second.
Hover over a timestamp or focus it with Tab to see its full precision. When the producer omits
event time, the **Log details** summary labels the observation or receipt time
used in its place. The
inspector fills the screen on narrow displays. It shows the full
message, available service, environment and time to receipt, and reported status
and duration for HTTP and gRPC request logs.
The **Duration** column shows that recorded request duration. A dash means
the log has no recognized request duration, which is common for ordinary
application messages.
Expand **Attributes**, **Source**, or **Timing and IDs** for typed values,
resource and instrumentation details, exact local timestamps with their UTC
offsets, and copyable IDs.
Use the API for the original typed OTLP fields.

The current results stay visible while a search runs. If you submit again, the
latest search takes priority over the pending result and over automatic refresh.
A slow search shows **Searching…** above the chart. When an in-place update
fails, the last displayed rows and chart stay visible. **Try again** retries
the update. You can also adjust the filters and search again.

If htmx is unavailable, searches and pagination open full pages. For no matches,
try a longer preset or choose **Clear filters** to keep the same dates and
remove the log filters. If a saved link fails, choose **Open Logs**. A transport
timeout appears in in-place updates and can return an empty HTTP 504 on direct
navigation.

The page supports English, German and Spanish with English fallback. Anyone who
can reach the HTTP route can query the same data as the API without a site login.

## 🔌 Query logs through the API

Use `einblick.v1.Service/ListLogs` over gRPC or
`POST /einblick.v1.Service/ListLogs` on the HTTP listener. Both use the
[versioned protobuf contract](../api/einblick/v1/service.proto) and read
committed records from local DuckDB.

With the development configuration:

```sh
curl --fail http://localhost:11000/einblick.v1.Service/ListLogs \
  -H 'Content-Type: application/pbjson' \
  -H 'Accept: application/pbjson' \
  --data '{"startTime":"2026-11-19T11:04:05.123456789Z","endTime":"2026-11-19T11:04:05.123456799Z","service":"e01-client","pageSize":20}'
```

These absolute timestamp bounds match the synthetic log fixture; send logs
first or expect an empty page. Use `application/pbjson` for canonical protobuf
JSON, including RFC 3339 Timestamp strings. The shared HTTP RPC transport owns
content negotiation. Generated gRPC clients call `ListLogs` on port `12000`.

## 🕒 Time and filter scope

`start_time` and `end_time` are required protobuf Timestamps. In protobuf JSON
they are RFC 3339 strings with an explicit
`Z` or numeric timezone offset and up to nanosecond precision, following
[AIP-142](https://google.aip.dev/142). The interval includes `start_time` and
excludes `end_time`. Equivalent timezone representations select the same window
and can continue the same query. Returned times are normalized to UTC.

Query time follows the stored event-time policy: Timestamp, then
ObservedTimestamp, then server receipt time. Original timestamps remain in each
record. Bounds must fit the stored unsigned OTLP time range, from the Unix
epoch through the exclusive upper boundary `2554-07-21T23:34:33.709551616Z`.
The configured maximum range still applies. API clients supply both bounds.

All supplied filters must match:

| Parameter | Meaning |
| --- | --- |
| `service` | Exact string `service.name` resource attribute; omitted/empty selects all services. |
| `severity` | Exact OTLP severity suffix, such as `INFO`, `ERROR`, `WARN2` or `UNSPECIFIED`; omitted/empty selects all severities. This is not a minimum threshold. |
| `text` | Case-sensitive literal substring of string bodies only. Attributes, resource/scope fields and non-string bodies are outside text-search scope. SQL and wildcard characters remain literal. |
| `trace_id` | Exactly 32 hexadecimal characters, either case. It matches the record's trace ID; omitted/empty selects correlated and uncorrelated records. |
| `page_size` | Positive page size up to the configured maximum. Omitted or zero uses the maximum. |
| `page_token` | Opaque continuation token returned by the previous page. Keep all other parameters fixed, including the effective page size. |

## 📄 Results and pagination

The response contains `meta`, `logs` and `next_page_token`.
`meta` carries shared request metadata such as `request_id` and
`user_agent`. Each log includes a volume-local `id`, protobuf `event_time` and
`receive_time` Timestamps, and typed OTLP
`resource`, `scope` and `record` messages.

Canonical protobuf JSON uses camelCase field names: `startTime`, `endTime`,
`traceId`, `pageSize`, `pageToken`, `nextPageToken`, `eventTime` and `receiveTime`.
The decoder also accepts the proto's snake_case names shown in the filter table.
Response IDs and other 64-bit integers are decimal strings; bytes use base64.
Timestamps are UTC RFC 3339 strings preserving nanoseconds. These messages retain
the complete original typed content.
Trace/span IDs inside the original record also use protobuf JSON's base64 form;
the query filter accepts hexadecimal IDs.

Results sort by event time descending, then ID descending. Duplicate
exports remain separate records. Pass the returned token as `page_token` with
the same bounds, filters and effective page size.

```mermaid
sequenceDiagram
    accTitle: Continue a log query
    accDescr: Keep the query parameters fixed and pass the returned token to read rows after the last result in descending order.
    participant C as Client
    participant E as Einblick
    C->>E: ListLogs with bounds, filters and page size
    E-->>C: First page and token if more rows exist
    C->>E: Same query plus token
    E-->>C: Next page after the token, with a new token if more rows exist
```

Each page reads the committed records visible to that request. New records
behind the cursor can appear on later pages. Records ahead of it, including
equal-time arrivals with higher IDs, require a fresh query. Existing records
appear once across pages.

Each page applies the current local retention cutoff to the original search.
If the cutoff excludes an earlier part of the interval, the page reports
its inclusive `effective_start_time` (`effectiveStartTime` in protobuf JSON).
Reuse the original request bounds when following the token.

An empty token means exhaustion. Token size is independent of filter length.
An empty first page means no matches. Protobuf JSON omits default-valued fields, so
`logs` and `nextPageToken` can be absent; generated
clients expose an empty collection and empty string respectively.
Use the Logs page's activity chart for a match count. Tokens continue across
ordinary restarts on the same database. Start a fresh query after replacing the
database and treat tokens as opaque.

## ⏱️ Bounds and failures

Required [query configuration](configuration.md#-local-telemetry-queries) limits page
size, selected range, timeout and active queries. The query timeout covers queue
waits and SQL work together. Cancellation propagates to DuckDB.
The HTTP request timeout can end the client request earlier. Failed queries
return an error without a page.

| Outcome | HTTP result | gRPC result |
| --- | --- | --- |
| No matches | `200`, empty page. | `OK`, empty page. |
| Entire range is outside local retention | `410 Gone`. | `OutOfRange`. |
| Invalid bounds, filters, page size or token; changed pagination parameters | `400`. | `InvalidArgument`. |
| Cancelled request | `499` when the connection can still carry a response. | `Canceled`. |
| Deadline exceeded | `504`. | `DeadlineExceeded`. |
| Local query failure | `503`. | `Unavailable`. |

Errors use go-service's safe error responses. A disconnected client may receive
no response. No partial coverage or successful empty result is substituted for
a failed database read. On stdout, filter by `component=logs` for log queries
or `component=traces` for trace queries.
Successful-query diagnostics include returned count and duration.

## 🧵 Search and look up traces

Open `http://localhost:11000/traces` and choose a time range. Filter by exact
service, exact operation, minimum span duration (for example, `250ms` or `1.5s`), or span status (**UNSET**,
**OK**, or **Error**). These filters must all match the same root span (a span
without a parent ID). Each result shows the latest matching root span for that
trace, including its status and duration. If the root is outside the search
range or never arrived, you can still open retained spans by trace ID.
Trace rows show **HTTP** for `otelhttp` and **gRPC** for `otelgrpc`.
An orange **SQL** badge identifies scopes whose final path component is
`sql` or `otelsql`, including Goose migration spans. Hover over the badge or
open **Source** in span details to see the full instrumentation scope.
For a trace ID you already know, enter it and choose **Search** to
open its drawer over the current results. The lookup uses the interval and
filters that produced those results. Unsubmitted form edits stay in the form.

Select a trace row to open its waterfall in the same right-hand drawer used
for log details. Close the drawer with **Escape** or **Close trace details**
to return to the same search row. **Open trace** in a log opens the waterfall
over the log details. Copy the address bar while the drawer is open to share
the trace and its exact interval. Back closes a drawer opened from the page,
and Forward reopens it. If the saved interval has expired or exceeds
the current search limit, the bookmark still opens retained spans and shows
why the original search is unavailable.

On **Logs** and **Traces**, choose a configured service name or **All services**
from the **Service** dropdown, then select **Search**. Switching tabs keeps
the selected service and time range, even when the destination has no records
for that service.

**Trace activity** counts each matching trace once, in the bucket where its
latest matching root span started. Upstream sampling can omit requests from both
the results and the chart. With JavaScript enabled, hover over **Sampling**
beside the page title or focus it with Tab to read this reminder.
The initial rows are available while activity loads. **Retry** reloads activity
if that request fails. Select an interval in the chart to search it. On either
chart, Tab to the bars and use Left or Right to inspect bucket counts.
Hold Shift while moving to extend the range,
then press Enter or Space to search it.
**Auto-refresh** starts at **Off** on a full page load. Choose **5s**, **10s**,
or **15s** to update the matching rows and activity together. Updates pause
while the drawer is open, focus is in the chart or results, or you are editing Custom dates.

Opening the waterfall loads all retained spans for the trace ID in chronological
order across services, including spans outside the original search interval.
Use a parent span's chevron to fold or unfold its descendants. Folded spans
still contribute to the shared time scale. If folding hides the selected span,
the parent you folded becomes selected.
Open a span to inspect its exact times, IDs, attributes, source and events.
Selecting a span updates the details below the waterfall. Expand
**Attributes**, **Source**, or **Timing and IDs** as in Logs. With JavaScript
enabled, hover over an **UNSET** badge or focus it with Tab to see its explanation.
**UNSET** is OpenTelemetry's default span status. Instrumentation commonly leaves
it unset on success. When checking a known HTTP 5xx or gRPC `INTERNAL` failure, set
**Span status** to **Error** and search the root span's service and time range.
Open a trace by ID to investigate failures in its child spans.
Open **Attributes** to inspect any recorded HTTP or gRPC response code.
A trace result's **Duration** is for the span shown in that row.
A missing-parent label means the referenced parent was unavailable at lookup time.
In **Timing and IDs**, **Find related logs** uses the trace ID and the original
search interval. When you open a trace from Logs, the return link also keeps
your service, severity, and message filters.
**Back to trace search** keeps the original span filters and exact interval.

Search and paging update results in place when htmx is available. A failed
update keeps the displayed results and offers **Try again**. A rolling URL
such as `/traces?window=15m` searches up to now on reload. A fixed lookup link
opened from a search result or a log carries exact start and end timestamps
for the return link. The page and partial views use English, German or
Spanish according to browser preferences.

### Query traces through the API

Use `einblick.v1.Service/ListTraces` and `einblick.v1.Service/GetTrace` over
gRPC or the corresponding HTTP RPC POST routes. `ListTraces` requires
`start_time` and `end_time`. It searches all spans starting at or after the
start and before the end and shows the latest matching span per trace.
If retention clips a search, the response carries
`effective_start_time`. `GetTrace` takes only `trace_id` and returns all retained
spans for that ID across services in one response. [Query limits](configuration.md#-local-telemetry-queries)

```sh
curl --fail http://localhost:11000/einblick.v1.Service/GetTrace \
  -H 'Content-Type: application/pbjson' \
  -H 'Accept: application/pbjson' \
  --data '{"traceId":"0102030405060708090a0b0c0d0e0f10"}'
```

Replace the example ID with a retained trace ID. The
trace ID is a nonzero 32-character hexadecimal value. Returned span, resource
and scope use the complete typed OTLP messages and canonical protobuf JSON.
Original byte fields, including IDs on a span, use base64. Original OTLP nanosecond timestamps are decimal strings in protobuf JSON.

`ListTraces` returns latest-first summaries for distinct traces. Its
`min_duration` filter is inclusive and uses the same protobuf Duration type as
the summary’s `duration`. For 250 milliseconds, send `"minDuration": "0.250s"`
in protobuf JSON. Negative durations and thresholds exceeding the unsigned OTLP
nanosecond range return `InvalidArgument`.
Omit `status` to match all spans or select
an exact OTLP value with `STATUS_CODE_UNSET`, `STATUS_CODE_OK` or
`STATUS_CODE_ERROR`. Explicit `UNSET` includes spans without a reported
status. `ListTraces` accepts `page_size` and `page_token`. Search order can change
as new spans arrive.

In a `GetTrace` response, follow `resources[].scopes[].spans[]`. Each resource and
scope carries its original OTLP metadata and schema URL. Each scope lists its spans
by ascending start time. For a cross-service timeline in protobuf JSON, combine
the groups and compare each record’s `startTimeUnixNano` as an unsigned integer.
An unknown trace ID returns no resource groups.

Each span’s `parent_state` is
`PARENT_STATE_ROOT` when it has no parent ID, `PARENT_STATE_PRESENT` when
its parent is retained, or `PARENT_STATE_MISSING` when the
referenced parent could not be found at lookup time.
See the [versioned protobuf
contract](../api/einblick/v1/service.proto) and [query failures](#-bounds-and-failures).
