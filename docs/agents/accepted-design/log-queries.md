# Accepted design for log queries

These entries are part of the [accepted-design index](../accepted-design.md).

## Browser appearance

Use the existing light palette by default. Apply the dark palette through CSS
`prefers-color-scheme` so the open page follows changes to the browser’s
appearance preference. Set `color-scheme` so native controls match.
[Frontend requirements](../../requirements.md#86-embedded-frontend)

## Shared browser layout

Use the shared query heading and form for Metrics, Logs and Traces. Each view
supplies its signal-specific fields and search route. The heading uses the
shared Auto-refresh control and the views share its browser timer. Remember
the Auto-refresh interval in browser-tab session storage so it carries over
between views and on reload. Default to Off before a choice is saved.

Use the browser's cross-document transition for full-page navigation when the
browser supports it and the user allows motion. Keep the shared header steady
while the page content crossfades. Reserve space for icons and Auto-refresh
while the browser loads their assets and initializes the controls.

Use Lucide outline icons in the navigation, headings and detail sections of
all three views. Keep the text labels and reuse the browser favicon beside
the Einblick wordmark. Load the pinned Lucide icon font stylesheet from
jsDelivr with Subresource Integrity. Full pages and refreshed results use
the same icon classes.

## Shared Logs and Traces navigation

Redirect the home URL (`/`) to `/logs` with HTTP 302. The first visit uses the
standard Logs defaults, including all services and the recent time window.

Use the same top navigation and **Service** dropdown on Logs and Traces. Offer
the [configured service names](telemetry.md) and **All services**. A selected
name matches exactly. Keep the applied service, time preset and exact interval
when switching views.
Open trace rows, trace ID searches and links from logs in the right-side drawer
over the current view. Open the waterfall across retention and carry the original
log interval and filters through the link back to related logs. A saved trace
opens even if its search interval has expired or exceeds the current limit.
Show the reason in the search results. Use the exact applied interval and filters
when opening a trace by ID. Put the fixed trace link in the address bar while
the drawer is open and return to the originating view on close. Use the Logs detail layout for selected spans, with
Attributes, Source, and Timing and IDs. Show recorded durations in both result
tables and label span status with text as well as color.
Show the sampling explanation beside the Traces heading with the shared
JavaScript tooltip on hover or keyboard focus.
Use log severity and span status for row accents and interaction tints.
Use the Info blue for OK spans and the Warn amber for UNSET spans.
Explain UNSET with a status tooltip. Show retention clipping on the search and
missing parents in the waterfall drawer. Keep exact span times under
**Timing and IDs**. Put correlation actions in the same aligned row in that
section on both views. Show the trace ID there as copyable text.
Keep duration badges blue across both tables. Label `otelhttp` with a teal
HTTP badge and `otelgrpc` with a violet gRPC badge. Use the orange SQL badge
when the final scope path component is `sql` or `otelsql`. Shorten other
package paths and keep the full instrumentation scope name under Source.
Use the same chevron on Logs and Traces result rows. Align the drawer's left
edge with the Message or Operation column when the viewport has room, and
use a full-width drawer on narrow screens. Give the waterfall room for compact
rows with indented child spans and durations next to their bars. Align elapsed
time labels above the bars. Use a single unit and omit unnecessary decimal
zeros. Keep the status labels and show the selected span's details below the
waterfall. Give spans with children a chevron to fold or unfold their
descendants. Select the visible parent if folding hides the selected span.
Load all retained spans when the drawer opens. Keep one shared time scale
across expanded and folded spans.
Keep search, table, drawer and timeline assets in component files in the
owning view and register them in the site-owned manifests. Both pages load
`site.css` and `site.js` so the trace drawer and waterfall work from either view.
[Browser trace queries](../../queries.md#-search-and-look-up-traces)

## Browser time selection and refresh

Use `KeepExactBounds` for the applied time selection across all three views.
The **Custom** picker produces links with exact start and end timestamps.
Use `window` for rolling links, and keep `search_window` on exact continuations
that need to remember a rolling preset.

The Logs page opens on the last hour, capped by the configured query limit.
For rolling selections, the address bar keeps the duration so reloads start
a fresh search up to now, including after paging. Pagination and investigation
actions can use the exact
applied bounds. Apply the shared controls on every time-filtered view.
Use compact labels for duration presets, including `3d` and `7d` for days.
Offer `3h`, `6h` and `12h` between `1h` and `24h` for investigations that span
part of a day.
[Time controls](../../requirements.md#time-controls) ·
[Log queries](../../queries.md#-investigate-logs-in-the-browser)

Reuse the [browser time selection package](../../../internal/site/timerange) for
presets, exact bounds and reload durations. The
[Logs query package](../../../internal/site/logs/query) binds log-specific filters
and builds continuation links. The repository validates the cursor against the
executed query.

When adding a custom range, reveal its date-and-time fields below the
preset buttons. Size both inputs to fill the available form width and give
them accessible names instead of visible labels. Keep **Search** beside
**Reset** so one submit action applies the time range and other filters.

Custom searches and range selections from the activity chart retain their
absolute URL bounds on reload. Use the browser's time zone for displayed
times and Custom inputs. Show a pill with the time-zone city beside **Custom**
while the dates are visible. Use the full time zone in the accessible names
of the date inputs. Show full timestamp precision in the browser's time zone
in **Timing and IDs** and keep the underlying timestamps in UTC.
Convert Custom values to UTC on submit and keep the exact applied instant when
the field is unchanged. Reject skipped local times and use the earlier
occurrence for newly entered repeated times. Shareable fixed ranges use RFC
3339 bounds.
[Browser log queries](../../queries.md#-investigate-logs-in-the-browser)

Load initial rows before fetching the activity chart and total in Logs and
Traces. Their activity routes use a shared chart fragment for the initial
chart and its retry. Each controller supplies the bucket label. Explicit
searches and timed refreshes return the rows, chart and count in one response
using the same DuckDB snapshot and retention cutoff. Paging keeps the
existing chart and count.
Full-page query timeouts use the shared HTTP 503 response to show Einblick's
localized message behind Cloudflare. Searches, lookups and activity requests
that load a fragment report the deadline with HTTP 504.
Show the exact count on the right of the chart heading. Stack it below the
heading when space is tight.
Show the bucket size beside the chart title and reuse the Custom time-zone label
on the last time label. Use the same custom tooltip style throughout Logs.
Use the bucket-size tooltip to explain what each bar counts and how to drag
across the chart to search a range. Show the full range end timestamp on hover
or keyboard focus and defer timed updates while the chart has focus. Keep the
localized **Through** format in activity responses for already-open tabs
running the previous browser assets.
Use the same time-zone label with the timestamp-specific UTC offset in chart
and table tooltips and in **Timing and IDs**. Show the zone once for ranges
whose endpoints have the same offset. Show bucket details on hover and the
selected interval while dragging. Give the chart one tab stop for its buckets.
Use arrow keys to inspect counts, Shift with arrows to extend the range, and
Enter or Space to search the selected interval. For minute-sized or larger buckets, show
the enclosing minutes. Round finer buckets to the nearest second, respecting
UTC offset changes.
Searches from the chart use exact bounds. On page entry, show **Updating
count…** while activity loads. Replace that message with the total or **Match
count unavailable** when the activity request finishes. Render the pending
activity panel with the first results so loading the chart keeps the rows in
place. Offer a chart retry if its initial load fails. Cancel any pending
standalone chart request when a successful refresh replaces the displayed
results. Use `queries.timeout` as the browser deadline for standalone activity
requests, including the response body. Show the existing chart timeout feedback
when that deadline expires.
Show **No matches** and a wider-range hint in the Logs empty state.

Keep the chart, match count and search status areas in the layout while their
contents update. Keep Search and Auto-refresh available, give the latest
submitted search priority and skip timed refreshes while a search or activity
request is active. Turning Auto-refresh off discards any timed update waiting
to be displayed. If either query fails during an update, keep the last
displayed rows and chart. Keep the failure banner to the error reason and
**Try again**, which reruns the search and chart queries for the update.
Metrics and Traces retry completed HTTP timeouts and rate-limit responses
on a later tick, waiting for a valid `Retry-After` deadline. Connection loss,
other failures, and failed manual requests pause timed updates until a
manual search or retry succeeds.

## Search sources

The query API and the Logs page both read local DuckDB.
[ListLogs protobuf contract](../../../api/einblick/v1/service.proto)

## Local retention boundary

Show **Partial range** beside the page title on Metrics, Logs, and Traces when
local retention clips the search. Place it after **Sampling** on Traces. Its
tooltip explains that older data is outside local retention. Use the same
notice on full pages and after searches, pagination, and automatic refresh.

Search the retained part of an overlapping interval and report its effective
start. Return an expiration error for wholly expired intervals. Keep page
tokens bound to the original request so a moving cutoff can trim the search
without invalidating pagination. Use local retention for the oldest
selectable Custom date. Accept past and future log timestamps and keep the
Timestamp, ObservedTimestamp, then receipt-time selection.
[Log query behavior](../../queries.md)

## Embedded SQL lookup

Embed the SQL directory in its owning package. Log storage loads its SQL once
during construction and uses `MustLookup` for paths fixed in code. A missing
path panics with its filename when the operation reaches it. The migration
module checks the six required Goose history queries when it constructs the
querier for the migrator.

## Search admission

Allow one active local query across all three signals, including log and trace activity. The
request deadline includes admission waits and SQL execution. A synchronized
refresh uses one admission and deadline for both reads.
[Query configuration](../../configuration.md#-local-telemetry-queries)

## Response work after repository admission

The query repository releases admission when it returns a page. The API and
MVC callers then convert, encode or render that page. The result limit counts
rows, so repeated resource and scope data can still produce a large response.

The owner deferred response-byte budgeting and extending admission through
response completion. Treat these as unresolved resource-policy decisions when
reviewing or changing the query path.
[Query review](https://github.com/alexfalkowski/einblick/pull/30#pullrequestreview-5990925769) · [MVC follow-up](https://github.com/alexfalkowski/einblick/pull/32#pullrequestreview-5997163742)
