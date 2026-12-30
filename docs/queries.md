# 🔎 Telemetry queries

[← Back to README](../README.md)

Open [Einblick](http://localhost:11000/) and sign in to start at Logs. Use **Sign out** in the header to end the session. Sign-in and sign-out need JavaScript. When the session expires, the next navigation or in-page search opens sign-in. [Browser access](configuration.md#-browser-access)

If a shared link takes you to sign-in, sign in and reopen the original link to see the investigation.

## 📈 View service metrics in the browser

Open `/metrics`, choose a **Service** and time range, and select **Search**. Leave **Instance ID** blank to include all instances, or enter an exact `service.instance.id`. If several service namespaces reuse an ID, the picker lists it once. Selecting it includes all matching workers. Metrics uses `service.namespace` to distinguish those workers when calculating readings and request coverage. Workers without a namespace share the default namespace.

**Protocol** narrows the server panels. Outbound and System panels keep the selected service, instance and time range. [Service catalog](configuration.md#-service-catalog)

Select **Inbound**, **Outbound** or **System** to hide or show its charts. Each section starts open and keeps its state during in-page refreshes.

Read the Inbound and Outbound charts from left to right.

| Panel | Completed per minute | Percentage that failed | Time in ms | Failed per minute |
| --- | --- | --- | --- | --- |
| HTTP | Request rate | Error share | Duration | Failed requests |
| gRPC | Call rate | Error share | Duration | Failed calls |
| SQL and Redis | Operation rate | Error share | Duration | Failed operations |

Compare **Error share** with failures per minute to judge impact. For example, if traffic doubles and the percentage stays the same, twice as many calls fail.

**Duration** highlights p95 alongside p50 and p99. If a high p99 makes the other lines hard to read, click **p99** or focus it and press Space or Enter. The chart rescales to the visible lines. Toggle the last visible line to restore all three. Bucket readings still include all three percentiles.

| Group | What counts as a failure |
| --- | --- |
| Inbound · HTTP and gRPC | HTTP shows separate 4xx and 5xx series. gRPC shows non-OK statuses. |
| Outbound · HTTP and gRPC | HTTP includes 4xx, 5xx and recorded transport failures. gRPC includes non-OK statuses. |
| Outbound · SQL and Redis | SQL counts instrumented driver operations. Redis counts each command or pipeline once and treats a missing key as a successful call. |

For inbound and outbound gRPC calls, Einblick reads `rpc.status_code` and falls back to `rpc.response.status_code` for older telemetry.

Each Outbound panel appears when matching telemetry is present in the selected range. Completion rates and Duration include calls with an unknown outcome. An error percentage requires traffic and complete outcome coverage. The last chart can still show known failures. Hover over or focus an affected bucket to see **Partial coverage**.

When a complete report confirms zero traffic, the request and failure rates are zero. **Error share** follows the zero line and **Duration** has a gap. Hover over or focus either chart to see **No requests**. There are no requests to time or use to calculate a percentage. A zero rate marked **Partial coverage** leaves **Error share** empty because missing reports could contain requests.

When a new series appears, such as the first HTTP 500 response for a route, earlier Error share readings stay visible. A retained reading before the selected range counts as an earlier report. If an established series misses a bucket while its instance is still reporting, Error share leaves a gap.

After a rollout, an old instance stops contributing to request and operation coverage after its last metric of any kind in the selected range. If it reports again within the range, the intervening gaps count as missing. Without a `service.instance.id`, established series remain expected through the end of the range.

Pool charts appear inside the **SQL** and **Redis** panels below their operation charts when the selection contains pool readings. Open connections shows total, idle and in-use connections from each pool's latest snapshot in the bucket. If a known pool omits its connections, or reports only one state without a total, a surviving total has **Partial coverage**. Connection waits shows acquisition waits per minute. Average wait pairs wait counts and durations from the same pool and collection interval, then divides their combined rates. When instrument timestamps differ, neighboring collections must confirm the pair. An isolated pair of differing timestamps leaves a gap. A pool can report elapsed wait time with zero new waits when an earlier wait finishes. A bucket with zero waits across all pools shows a gap. Missing or unusable pairs mark a surviving value as **Partial coverage**. SQL pool utilization shows the highest in-use share of a configured connection limit. It can exceed 100% when a pool still has more connections in use than its current limit. Redis pool timeouts counts acquisition timeouts per minute. If the exporter combines pools into a cardinality overflow series, affected charts show partial coverage for identifiable pools or a gap when only overflow readings are available.

When the selected range contains only pool metrics, the four operation charts show gaps. Hover over or focus a bucket to see **No samples**.

**System** shows four charts for Go runtime, with four more each for Filesystem and Host when those readings exist.

Go runtime shows memory, goroutines, heap allocations per minute and the p95 duration of garbage collection pauses. When the selection contains no GC pause histograms, the fourth chart shows heap bytes allocated per minute. Go-service v3.46.0 reports allocation throughput by default. Reporting pauses requires registering the OpenTelemetry runtime histogram producer and opting in to `go.memory.gc.pause.duration` on the client.

When several workers match, Go runtime shows the highest per-worker memory, goroutine count and GC pause p95 per bucket. A reporter that records zero GC pauses contributes no duration observations. A missing histogram from another reporter makes a surviving p95 partial. The overview adds allocation rates and throughput after calculating them separately for each instance. When an instance ID is absent, System distinguishes reporters by their resource attributes and resource schema URL. Reporters with identical resource metadata appear together.

Filesystem appears when the selected range has mount readings. Go-service reports writable Linux directory mounts backed by a `/dev/` source, excluding FUSE. Available space is what an unprivileged process can write. Utilization is used space divided by used plus available space from the same sample. Total capacity includes the reserved space. Space consumption rate measures the change in writable space over time. Positive values show consumption and negative values show reclaimed space. The first visible bucket can use a retained reading from before the selected interval. The rate has a gap when the reporting instance or device changes, or capacity changes or is unavailable. If usage arrives before its matching capacity reading, available space updates immediately and the consumption rate waits for that reading. Each mount path keeps one line across pod replacements. In each bucket, Einblick uses the latest capacity and usage samples from the same instance and device. The newest reading determines which instance and device to use. Missing measurements leave gaps. If pods with distinct IDs use separate volumes at the same path, select an **Instance ID** to inspect one pod. Filesystem shows each mount path with capacity, used-space or free-space observations.

Host shows process CPU in cores, host CPU time outside idle (including I/O wait), available host memory and network throughput in receive and transmit directions. Each bucket takes the highest reported CPU use and per-direction network rates, and the lowest reported available memory. The first host CPU or network reading after a reporter starts or resets establishes the baseline. Delta exports also need a preceding observation ending at the interval start. The next continuous reading supplies the first rate. On Linux, network throughput covers the interfaces visible to each reporter.

Hover over or focus a Metrics heading to learn what the section, panel or chart covers. Chart headings also explain which patterns are worth investigating. Hover over or focus a chart bucket to see its readings in a popup, including gaps. The dashboard shows all time-based rates per minute. Filesystem consumption, heap allocation throughput and network throughput use MiB/min. One MiB equals 1,048,576 bytes. Each reading is a rate calculated over the available observations in its bucket. Units appear beside chart titles and in readings, such as `0 req/min` and `2.3 %`. Axes use short labels. Inspect a bucket to see the reading in your page language, such as `12,345 alloc/min` in English. A tiny positive rate can appear as `<0.001 alloc/min` and an exceptionally large rate as `>9 quintillion alloc/min`. Charts use the full readings to plot the data. In the Filesystem legend below the primary plots, hover over or focus a mount to highlight its series. Hover a line for its reading or focus a bucket to see all series. Press Escape to close the popup. With JavaScript unavailable, hover over a bucket for its UTC interval and readings. The popup shows **Partial coverage** when the inspected bucket or mount has incomplete coverage. On a System chart, a bucket also has partial coverage when one series has a reading and another that reported the same instrument has no sample. Missing samples leave a break in the line, including at the right edge of a rolling range. A measured zero stays on the zero line. Hover over or focus an interval with missing data to see **No samples** and its exact bounds. When the selected service and filters have no dashboard readings in the range, **No metrics for this service and time range.** appears once beneath the filters. Stale or unusable readings have their own labels. The current charts stay visible while **Search** runs, including when you select or clear an instance.

A single row above each chart shows deployments for the selected service. A rocket marks a deployment, an up arrow marks an upgrade and a curved arrow marks a rollback. Each icon has its own count, including 1 for a single event. When badges would overlap, they share a badge. For example, three upgrades and one rollback appear as ↑ 3 ↶ 1.

Hover over a grouped badge or focus it to see the time range and totals by action. Click it or press **Enter** to open the list. Select an event to mark its exact time across the charts. Hovering over or focusing an individual badge also shows this guide, along with the action, UTC time, environment and artifact. Narrow the time range to separate nearby events. Events at the same instant always share a badge and have separate entries in its list.

Without JavaScript or browser support for popovers, expand **Deployment details** above the charts to see every event in place of the badges. Deployments apply to the service as a whole, including when you filter readings by instance. Open **Events** to browse deployment history.

Drag a chart to search a narrower interval, or click a bucket for its exact bounds. Use the arrow keys and Enter to select a bucket with the keyboard. A server chart selection also applies its protocol.

Einblick merges compatible duration histograms before estimating percentiles. Rates use elapsed time within each stream. The first duration bucket starts at zero, and an idle instance contributes no latency observations. SQL overflow contributes to Operation rate and Duration, with partial or unavailable failure coverage. Runtime and Redis connection levels use cumulative sums.

## 🔗 Investigate a request across signals

Open **Instance ID** on any of the three pages to find workers in the applied service and time range. Metrics lists workers that sent metric points, Logs lists workers that sent log records, and Traces lists workers that sent spans. The most recent reporters appear first. The list covers the entire interval, including workers outside the current results page or other search filters. With **All services** on Logs or Traces, it includes reporters across services.

Select an ID to apply it immediately, or type an exact ID and select **Search**. Use the clear button to remove the instance filter. Selecting and clearing preserve the applied time range and other filters. Apply a new service or time range to update the suggestions. With JavaScript disabled, open **Reported in this time range** above the results to follow an instance link. Use **Clear instance filter** there to return to the same interval.

1. In **Metrics**, select the service and, if known, enter its exact **Instance ID**. Open a bucket or drag across the part of the HTTP or gRPC chart you want to investigate.
2. Choose **Logs** or **Traces** in the top navigation. The destination opens with the applied service, protocol, instance and interval. A chart selection uses fixed bounds, so you can share the URL or reload the same interval. Leave **Instance ID** blank to investigate all instances of the service.
3. In a log's **Timing and IDs**, choose **Open trace**. For a trace search, open a matching row or enter a known trace ID. The waterfall includes all retained spans for that ID, including spans from other services and outside the original interval.
4. Open **Timing and IDs** in the span details and choose **Find related logs**. This searches the original interval and shared selectors for the trace ID. If you opened the trace from Logs, the link also keeps the message and severity filters. Close the drawer to return to the originating results.

The Logs protocol filter uses the request log's `system` attribute. The Traces filter uses the root span's `otelhttp` or `otelgrpc` instrumentation scope. Choose **All protocols** to include records with other or missing instrumentation, such as background worker logs. Instance IDs match exactly on all three views. Switching views carries the filters from the last successful search.

When you open **Metrics** from a service outside the catalog, the page names the service and keeps your interval. Choose a configured service and select **Search** to open its dashboard for that interval.

## 🔑 Authenticate API requests

Send `Authorization: Bearer <token>` on every HTTP API query. Use TLS for private tokens. A missing or unrecognized bearer token returns HTTP 401. A valid token whose subject lacks permission for the requested method returns HTTP 403. Internal gRPC queries use no bearer token by default. [Configure tokens and query permissions](configuration.md#-query-api-authentication)

For the localhost examples only, set the quickstart's public test header.

```sh
AUTH="Authorization: Bearer einblick_test_$(printf '%043d' 0 | tr 0 A)"
```

## 📊 Query metric series through the API

Use `einblick.v1.Service/ListMetrics` to discover retained instruments. Filter by exact `service` or `service_instance_id`. Omitted filters include all sources, including services outside the browser catalog. Copy a descriptor from `metrics` into the `metric` field of `einblick.v1.Service/QueryMetrics`. Both methods use the [versioned schema](../api/einblick/v1/service.proto) over gRPC or HTTP RPC.

With the quickstart running, visit a browser page and wait for the metrics exporter to send a batch. Use `curl`, `jq` and the [recent time bounds](#-time-and-filter-scope) below to query an Einblick gauge.

```sh
RPC=http://localhost:11000/einblick.v1.Service
METRIC=$(curl --fail --silent --show-error "$RPC/ListMetrics" \
  -H "$AUTH" -H 'Content-Type: application/pbjson' -H 'Accept: application/pbjson' \
  --data '{"service":"einblick"}' |
  jq -ce '[.metrics[]? | select(.kind == "METRIC_KIND_GAUGE")][0] // empty')

jq -n --argjson metric "$METRIC" --arg start "$START" --arg end "$END" \
  '{metric:$metric,startTime:$start,endTime:$end,calculation:"METRIC_CALCULATION_LAST_VALUE"}' |
  curl --fail --silent --show-error "$RPC/QueryMetrics" \
    -H "$AUTH" -H 'Content-Type: application/pbjson' -H 'Accept: application/pbjson' \
    --data-binary @-
```

| Calculation | Supported instruments | Result |
| --- | --- | --- |
| `METRIC_CALCULATION_LAST_VALUE` | Gauges and sums | Latest observation in each bucket, in the instrument's unit. An OTLP integer uses exact `int_value`. |
| `METRIC_CALCULATION_RATE` | Monotonic sums and histograms | Sum increase per second, or histogram observations per second in `1/s`. |
| `METRIC_CALCULATION_PERCENTILES` | Explicit histograms | p50, p95 and p99 in the instrument's unit. |

The response normally contains one `time_series` per resource, scope and set of point attributes. The original OTLP headers and typed point attributes let clients label and compare series. Use `service_instance_id` to select workers with that ID, or `METRIC_GROUPING_COMBINED` to combine matching series. Combining adds calculated rates or latest values, and merges compatible histogram buckets before calculating percentiles. Combined numeric values are doubles. For latency spread, callers can divide p99 by p50 when both are available and p50 is positive.

Both operations return a `next_page_token` when more results remain. Keep the same request filters and calculations on later pages. You can change `page_size`. Zero selects the configured maximum, and larger sizes are capped. Each series contains chronological UTC-aligned buckets. Allow up to 61 buckets for ranges of one hour or less and up to 60 for longer ranges. Use each bucket's `start_time` and `end_time` to read its exact bounds. Queries assign an interval to the bucket containing its collection time and can use a retained predecessor before the requested start. Percentile interpolation uses finite buckets and omits estimates in open-ended buckets. Incompatible histogram layouts make the combined distribution unavailable.

`COVERAGE_OBSERVED` includes recorded zero values. `COVERAGE_NO_DATA` identifies gaps, and `COVERAGE_STALE` identifies explicit OTLP no-recorded-value markers. `COVERAGE_PARTIAL` identifies usable values with known omissions. For example, if two delta intervals in a bucket have a gap between them, its rate uses the observed time and its percentiles use the recorded histogram counts. The same rule applies when a cumulative stream resets after a gap. In a combined bucket, missing contributions from a selected series make a usable result partial. A delta histogram can supply percentiles without a start timestamp. Its rate requires a known duration. A reported zero count adds no observations to a combined distribution. `COVERAGE_UNAVAILABLE` identifies observations without a usable result. Invalid instrument or calculation combinations return HTTP 400 or gRPC `InvalidArgument`. An overlapping range reports `effective_start_time`. A wholly expired range returns HTTP 410 or gRPC `OutOfRange`. Metric reads share the local query admission and deadline with logs and traces. [Query limits](configuration.md#-local-telemetry-queries)

## 🖥️ Investigate logs in the browser

Open `/logs` and filter by service, protocol, instance, **Message**, severity or hexadecimal trace ID. **All services** includes unnamed services. The severity choices match Debug, Info, Warn, Error and Fatal exactly. The table highlights matching message text. To clear only that filter while keeping the applied interval, choose **×** or **Clear search**.

- **Inspect a result.** Open a row for the full message. Expand **Attributes**, **Source**, or **Timing and IDs** for typed fields, source metadata, exact timestamps and copyable IDs. A dash in **Duration** means the log lacks a recognized request duration. When event time is absent, the drawer labels the observation or receipt time used instead.
- **Explore a burst.** Hover over **Log activity** to inspect bucket counts. Drag to search the selected interval, or Tab to the bars, move with the arrow keys, extend with Shift and press Enter. The chart and count describe the same search as the result rows. Paging keeps the chart and exact bounds.
- **Recover a view.** If an in-page search fails, the last results remain visible. Select **Search** after a timeout or **Try again** for other errors.

## 🚀 Browse deployment history in the browser

Open **Events** at `/events` to see confirmed deployments, upgrades and rollbacks, newest by occurrence time. Choose a **Service** and **Time range**. Enter an exact **Environment** ID to narrow the search, or leave it blank to see all environments. **Next page** keeps the filters and exact bounds.

**Deployment activity** counts all matching deployments by occurrence time. Select a bar or a range to narrow the search while keeping the service and environment. In-page pagination keeps the current chart and count.

Open an artifact in the results to see its deployment details, including the exact occurrence and receipt timestamps, environment, event source and ID. Choose **Open Logs**, **Open Traces** or **Open Metrics** to investigate the event's service over the exact search interval. **Open Metrics** appears only for services with a [configured dashboard](configuration.md#-service-catalog). All three links omit the Events environment filter, so the destination can show data from other environments with the same service name. The destination reports partial or expired history when its retention cutoff limits the interval.

Events uses the local retention window and distinguishes an empty search from an unavailable query. [Confirmed deployment intake](ingestion.md#-confirmed-deployments)

## 🗓️ Time ranges and refresh in the browser

Search opens on the last hour, capped by the query limit. A rolling URL such as `/logs?window=6h` advances to now on reload. A **Custom** range or chart selection keeps exact start and end timestamps in the URL. Share that link to reopen the same interval. When local retention clips the search, Metrics, Logs, Traces and Events show **Partial range** beside the page title. A wholly expired range shows an expiration message. [Query limits](configuration.md#-local-telemetry-queries)

Logs, Traces and Events group the default hour by UTC minute. An hour starting at 10:30:15 UTC has 61 buckets, including 45 seconds at the start and 15 seconds at the end. Longer ranges use up to 60 buckets.

Metrics widens the buckets when the selected service has a longer [configured reporting interval](configuration.md#-service-catalog). For example, a service exporting every two minutes gets two-minute buckets in the one-hour view and five-minute buckets in the three-hour view. Rates still use units per minute. Hover over or focus a gap caused by missing samples to see **No samples** and the exact interval. A **Duration** gap during confirmed zero traffic shows **No requests**.

Custom dates and display times use the browser’s time zone, with exact timestamps and offsets in tooltips and details. The picker rejects skipped local times and uses the earlier occurrence of a repeated time. Reapplying unchanged saved fields preserves their original instants. Without JavaScript the page uses UTC.

A thin bar below the page title appears while the view loads, searches or refreshes. You can keep reading the current results while an update runs.

**Auto-refresh** defaults to **Off**. Choose **15s**, **30s**, or **60s** to update the applied search in place. Your choice carries over when you switch between Logs, Metrics, Traces and Events or reload in the same browser tab. Logs, Traces and Events refresh the rows, chart and count together. Updates pause during searches, while editing Custom dates or while focus is in the results. Open result drawers also pause updates. **Search** applies new filters and takes priority over a timed update. After a failed timed update, all four views keep the last results visible. A red pill beside the title shows **Query timed out** when a request times out or **Refresh failed** for other failures, including connection loss. Auto-refresh keeps retrying at the selected interval and honors valid `Retry-After` delays on timeout, rate-limit and service-unavailable responses. The pill clears after a successful update. After a failed manual update, use **Search** or **Try again** to resume timed updates. Logs, Metrics, Traces and Events open with the selected filters and results together. Without htmx or JavaScript, **Search** and pagination open full pages. On Logs, Traces and Events, each activity bar links to the same filters over its exact interval. Metrics bucket links and direct trace links also work. Einblick returns HTTP 503 and shows a red **Query timed out** pill beside the page heading. A full-page timeout keeps the search controls and selected filters, including a service outside the catalog. If a saved time preset is unavailable, all four views use the default interval and keep the other valid filters. Logs, Traces and Events show their empty states. Metrics shows the requested time axis for each selected inbound and Go runtime plot. Bucket links become available after a successful query. Use **Search** to retry or change the filters. An in-page timeout keeps the displayed charts and tables. Select **Search** to repeat the timed-out request, or edit the filters and select **Search** to run a new query. In the trace drawer, **Try again** repeats a timed-out lookup. Switching views uses a brief fade in browsers that support page transitions when your system allows motion. The chart areas keep their space as they load.

If you see **Too many requests** (HTTP 429), wait for the delay shown on the page, then choose **Try again** to reopen the same URL with its filters. An in-page search keeps the last results visible while you wait. For a missing page (HTTP 404), choose **Open Logs** or use the navigation to start a new search.

All four pages follow the browser’s light or dark preference and support English, German and Spanish with English fallback.

## 🔌 Query logs through the API

Use `einblick.v1.Service/ListLogs` over gRPC or `POST /einblick.v1.Service/ListLogs` on the HTTP listener. Both use the [versioned protobuf contract](../api/einblick/v1/service.proto) and read committed records from local DuckDB.

With the development configuration, set the [test header](#-authenticate-api-requests) and [recent time bounds](#-time-and-filter-scope).

```sh
curl --fail http://localhost:11000/einblick.v1.Service/ListLogs \
  -H "$AUTH" -H 'Content-Type: application/pbjson' -H 'Accept: application/pbjson' \
  --data "{\"startTime\":\"$START\",\"endTime\":\"$END\",\"pageSize\":20}"
```

The quickstart exports its own logs, metrics and traces. Filter logs by service `einblick` to see its operational records. Generated gRPC clients use port `12000`.

## 🕒 Time and filter scope

Bounded searches use a start-inclusive, end-exclusive interval. Use RFC 3339 timestamps with an explicit offset in protobuf JSON. These shell variables give the examples a recent 15-minute range and require Python 3.

```sh
START=$(python3 -c 'from datetime import datetime, timedelta, timezone; print((datetime.now(timezone.utc) - timedelta(minutes=15)).strftime("%Y-%m-%dT%H:%M:%SZ"))')
END=$(date -u +%Y-%m-%dT%H:%M:%SZ)
```

Equivalent offsets select the same bounds. Returned times are UTC. Logs use their stored event time, falling back to observed time and then receipt time. The unsigned OTLP range runs from the Unix epoch to the exclusive upper boundary `2554-07-21T23:34:33.709551616Z`. The configured maximum range applies within that interval.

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

`ListLogs` returns `meta`, a page of `logs` and a `next_page_token` when more results remain. Each result contains its volume-local ID, event and receipt times, and the original typed OTLP resource, scope and record. Protobuf JSON uses lower camel case names such as `nextPageToken`, decimal strings for 64-bit integers, base64 for bytes and UTC strings for Timestamp fields. Query ID filters use hex. The decoder also accepts the proto’s snake case field names.

Logs sort by event time descending, then ID descending. Resend the original bounds, filters and effective page size with the opaque token. Each page applies the current retention cutoff and reports `effective_start_time` if that clips the left edge. Arrivals behind the cursor can appear on later pages. Refresh to see arrivals ahead of it. Continue across ordinary restarts on the same database, and start a fresh search after replacing it.

An absent or empty token means the query is exhausted. Protobuf JSON can omit empty fields, including `logs` when there are no results. Use the Logs activity chart for the total match count.

## ⏱️ Bounds and failures

Required [query configuration](configuration.md#-local-telemetry-queries) limits page size, selected range, timeout and active queries. The query timeout covers queue waits and SQL work together. Cancellation propagates to DuckDB. The HTTP request timeout can end the client request earlier. Failed queries return an error without a page.

| Outcome | HTTP result | gRPC result |
| --- | --- | --- |
| No matches | `200`, empty page. | `OK`, empty page. |
| Entire range is outside local retention | `410 Gone`. | `OutOfRange`. |
| Invalid bounds, filters, page size or token; changed pagination parameters | `400`. | `InvalidArgument`. |
| Cancelled request | `499` when the connection can still carry a response. | `Canceled`. |
| Deadline exceeded | `504`. | `DeadlineExceeded`. |
| Local query failure | `503`. | `Unavailable`. |

Errors use go-service's safe error responses. A disconnected client may receive no response. No partial coverage or successful empty result is substituted for a failed database read. On stdout, filter by `component=logs` for log queries or `component=traces` for trace queries. For successful log and trace searches, retained request summaries include `records` and `query_duration`. A trace lookup adds `spans` and `lookup_duration` so a full trace page can report both reads. The `duration` field measures the whole request. [Request sampling](configuration.md#-self-telemetry)

## 🧵 Search and look up traces

Open `/traces` and select a time range. Filter by service, instance, protocol, exact operation, minimum duration (such as `250ms`) or span status. The browser matches all filters against the same root span and lists the latest match for each trace. **Trace activity** counts each matching trace once at that span’s start time. Sampling can omit requests from both the chart and the list. Open **Sampling** beside the heading for details.

To find an **Operation**, type part of its name, such as `orders`, and select a suggestion like `POST /orders`. You can also enter the full name and choose **Search**. Both searches match the name exactly. Selecting or clearing an operation returns to the first page with the same time range and other filters.

Suggestions include distinct root span names observed across the full retained interval for the applied service, instance and protocol. They remain available even when the current operation, status or minimum duration hides those traces. Sampling can omit operations, so the list cannot tell you which operation had the highest failure rate.

Select a row or search for a known trace ID to open the waterfall over the current results. The ID lookup loads every retained span for that trace, including spans from other services or outside the original interval. Copy the URL to share the trace and investigation context. A saved trace can still open when its original search range has expired or exceeds the current limit. Close the drawer or use Back to return to the results.

| Goal | Action |
| --- | --- |
| Inspect a span | Select its row and expand **Attributes**, **Source**, or **Timing and IDs** below the waterfall. |
| Follow an error | Search the root operation with **Span status** set to **Error**, or open a trace ID to inspect child spans. Recorded response codes appear in **Attributes**. **UNSET** is the OpenTelemetry default and often appears on successful spans. |
| Follow a dependency | HTTP and gRPC badges identify `otelhttp` and `otelgrpc`. A SQL badge identifies scopes ending in `sql` or `otelsql`. Open **Source** for the full scope. |
| Follow a trace into logs | Open **Timing and IDs** and choose **Find related logs**. |
| Read a long trace | Fold a span’s descendants with its chevron. Folded spans still contribute to the shared scale. A missing-parent label means the parent was unavailable at lookup time. |

A result’s duration describes its matching root span. Use the waterfall to see each retained span on the shared scale.

### Query traces through the API

Use `einblick.v1.Service/ListTraces` and `einblick.v1.Service/GetTrace` over gRPC or the corresponding HTTP RPC POST routes. `ListTraces` requires `start_time` and `end_time`. It searches all spans starting at or after the start and before the end and shows the latest matching span per trace. If retention clips a search, the response carries `effective_start_time`. `GetTrace` takes only `trace_id` and returns all retained spans for that ID across services in one response. [Query limits](configuration.md#-local-telemetry-queries)

```sh
curl --fail http://localhost:11000/einblick.v1.Service/GetTrace \
  -H "$AUTH" -H 'Content-Type: application/pbjson' \
  -H 'Accept: application/pbjson' \
  --data '{"traceId":"0102030405060708090a0b0c0d0e0f10"}'
```

Set the [test header](#-authenticate-api-requests) and replace the example ID with a retained trace ID. The trace ID is a nonzero 32-character hexadecimal value. Returned span, resource and scope use the complete typed OTLP messages and canonical protobuf JSON. Original byte fields, including IDs on a span, use base64. Original OTLP nanosecond timestamps are decimal strings in protobuf JSON.

`ListTraces` returns latest-first summaries for distinct traces. Its `min_duration` filter is inclusive and uses the same protobuf Duration type as the summary’s `duration`. For 250 milliseconds, send `"minDuration": "0.250s"` in protobuf JSON. Negative durations and thresholds exceeding the unsigned OTLP nanosecond range return `InvalidArgument`. Omit `status` to match all spans or select an exact OTLP value with `STATUS_CODE_UNSET`, `STATUS_CODE_OK` or `STATUS_CODE_ERROR`. Explicit `UNSET` includes spans without a reported status. `ListTraces` accepts `page_size` and `page_token`. Search order can change as new spans arrive.

In a `GetTrace` response, follow `resources[].scopes[].spans[]`. Each resource and scope carries its original OTLP metadata and schema URL. Resources and scopes group by attribute content regardless of order. Each scope lists its spans by ascending start time. For a cross-service timeline in protobuf JSON, combine the groups and compare each record’s `startTimeUnixNano` as an unsigned integer. An unknown trace ID returns no resource groups.

Each span’s `parent_state` is `PARENT_STATE_ROOT` when it has no parent ID, `PARENT_STATE_PRESENT` when its parent is retained, or `PARENT_STATE_MISSING` when the referenced parent could not be found at lookup time. See the [versioned protobuf contract](../api/einblick/v1/service.proto) and [query failures](#-bounds-and-failures).
