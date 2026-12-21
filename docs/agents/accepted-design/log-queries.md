# Accepted design for log queries

These entries are part of the [accepted-design index](../accepted-design.md).

## Browser appearance

Use the [shared Einblick theme](../../../internal/site/assets/theme.css) on
all browser pages, including the missing-page view. Soft Silver is the default.
Apply Graphite through CSS `prefers-color-scheme` so the open page follows
changes to the browser’s appearance preference. Set `color-scheme` so native
controls match.

Neutral surfaces replace white panels and green-tinted backgrounds to keep
the focus on telemetry. Use indigo for primary actions, selections and focus,
with distinct colors for warnings and errors. Group the time presets in one
control and separate adjacent charts with subtle dividers.

Use one [tooltip style](../../../internal/site/assets/tooltip/tooltip.css)
across the site. Match the active palette and use a border and shadow to
separate tooltips from the page. Give each tooltip a heading and a colored
marker. Put the time range above chart readings and match each marker to
its series. For deployments, match the marker to the action and show the
exact UTC time, environment and artifact on separate lines. Show additional
details on hover and keyboard focus. Keep native titles as
fallbacks for table and waterfall details when JavaScript is unavailable.

[Frontend requirements](../../requirements.md#86-embedded-frontend)

## Shared browser layout

Use the shared query heading and form for Metrics, Logs, Traces and Events.
Each view supplies its own fields and search route. All four views
use the shared Auto-refresh control and browser timer. Offer 15s, 30s and
60s to reduce the frequency of automatic queries. Remember the selected
interval in browser-tab session storage so it carries over between views
and on reload. Default to Off before a choice is saved.

Use the browser's cross-document transition for full-page navigation when the
browser supports it and the user allows motion. Keep the shared header steady
while the page content crossfades. Reserve space for icons and Auto-refresh
while the browser loads their assets and initializes the controls.

Use Lucide outline icons in the navigation, headings, search labels and detail
sections of all four views. Keep the text labels and reuse the browser favicon
beside the Einblick wordmark. Load the pinned Lucide icon font stylesheet from
jsDelivr with Subresource Integrity. Full pages and refreshed results use
the same icon classes.

## Shared Logs and Traces navigation

Redirect the home URL (`/`) to `/logs` with HTTP 302. The first visit uses the
standard Logs defaults, including all services and the recent time window.

Use the same top navigation and **Service** dropdown on Logs and Traces. Offer
the [configured service names](telemetry.md) and **All services**. A selected
name matches exactly. Keep the applied service, time preset and exact interval
when switching views.

Operators maintain the catalog for the services they investigate. A direct URL
can still filter results by an exact service outside the catalog. On a
successful page, the **Service** dropdown shows **All services** for that
selection, so submitting **Search** without changing it searches all services.
A full-page timeout keeps the exact service available for retry.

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
owning view. Register styles in the CSS manifest and connect JavaScript modules
through explicit imports from the site entry point. Both pages load `site.css`
and `site.js` so the trace drawer and waterfall work from either view.
Keep one set of selectors and labels for full pages and refreshed results.
After an upgrade, reload open tabs to pick up the matching browser assets.
[Browser trace queries](../../queries.md#-search-and-look-up-traces)

## Browser time selection and refresh

Use `KeepExactBounds` for the applied time selection across all four views.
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
Raise the selected preset and show a checkmark beside its duration so the
selection is clear without relying on color. Separate **Custom** from the
presets with a divider and use a calendar icon for the date picker.
[Time controls](../../requirements.md#time-controls) ·
[Log queries](../../queries.md#-investigate-logs-in-the-browser)

Reuse the [browser time selection package](../../../internal/site/timerange) for
presets, exact bounds and reload durations. The
[Logs filter package](../../../internal/site/logs/internal/filter) binds
log-specific filters and builds continuation links. The repository validates
the cursor against the executed query.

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

Render the applied filters and results together when opening Logs, Metrics,
Traces and Events. Full-page searches, in-page searches, and timed refreshes
return log, trace or deployment rows, activity, and count from one DuckDB
snapshot and retention cutoff. In-page pagination keeps the current chart
and count. Full-page pagination renders the chart and count for the entire
search. Deployment activity counts by occurrence time and keeps the service
and environment filters when selecting a bucket or range.
Browser query deadlines use HTTP 503 for full pages and fragments, including
searches, trace lookups, and activity requests, even if the HTTP request
context has expired. Mark the response with `Einblick-Query-Error: timeout`
so in-page requests distinguish deadline expiry from other service failures.
On a full-page timeout, keep the search controls and selected filters. Show a
red **Query timed out** pill beside the heading and the usual no-matches state
in Logs, Traces and Events. Use htmx for in-page trace lookups so the drawer shares the
browser request deadline. The drawer shows a clock and offers **Try again**
when either deadline expires. Trace links open the full page when htmx is unavailable.
Show the exact count on the right of the chart heading. Stack it below the
heading when space is tight.
Show the bucket size beside the chart title and reuse the Custom time-zone label
on the last time label. Use the same custom tooltip style throughout Logs.
Use the bucket-size tooltip to explain what each bar counts and how to drag
across the chart to search a range. Show the full range end timestamp on hover
or keyboard focus and defer timed updates while the chart has focus.
Use the same time-zone label with the timestamp-specific UTC offset in chart
and table tooltips and in **Timing and IDs**. Show the zone once for ranges
whose endpoints have the same offset. Show bucket details on hover and the
selected interval while dragging. Give the chart one tab stop for its buckets.
Use arrow keys to inspect counts, Shift with arrows to extend the range, and
Enter or Space to search the selected interval. For minute-sized or larger buckets, show
the enclosing minutes. Round finer buckets to the nearest second, respecting
UTC offset changes.
Searches from the chart use exact bounds.
Show **No matches** and a wider-range hint in the Logs empty state.

Share one loading bar below the heading across all four views. Show it while
the page initializes and during in-page queries. Keep manual search
announcements available to screen readers and leave the bar still when
reduced motion is enabled.
Keep the chart, match count and search status areas in the layout while their
contents update. Keep Search and Auto-refresh available, give the latest
submitted search priority and skip timed refreshes while a search is active.
Turning Auto-refresh off discards any timed update waiting to be displayed.
Keep the last displayed results when an update fails. On a manual timeout,
show the timeout pill beside the heading and use **Search** to retry. Use the
shared failure banner with **Open Logs** when Einblick reports a missing page
and **Try again** for other manual errors. Failed manual requests pause timed
updates until a manual search or retry succeeds.
For timed updates, share the retry schedule and heading pills across the four
views so a transient failure recovers without user intervention. Use
**Query timed out** for deadlines and **Refresh failed** for other errors,
including connection loss. Keep retrying on later ticks. A 503 without
Einblick's timeout marker shows **Refresh failed**. Clear the pill after a
successful update.

On HTTP 408, 429, 503 and 504, honor `Retry-After` values expressed as seconds
or as an HTTP date with explicit `GMT`. Einblick's rate limiter sends seconds.
These are the supported formats for Einblick and its deployment intermediaries.

## Search sources

The query API and the Logs page both read local DuckDB.
[ListLogs protobuf contract](../../../api/einblick/v1/service.proto)

## Local retention boundary

Show **Partial range** beside the page title on Metrics, Logs, Traces and Events when
local retention clips the search. Place it after **Sampling** on Traces. Its
tooltip explains that older data is outside local retention. Use the same
notice on full pages and after searches or pagination. Update it on views
that support automatic refresh.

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

Require operators to set `queries.concurrency` to a positive integer so each
deployment explicitly budgets local reads alongside ingestion. Logs, Metrics,
Traces and Events share the limit, including log, trace and deployment activity.
The request deadline includes admission waits and SQL execution.
A synchronized refresh uses one admission and deadline for both reads.
[Query configuration](../../configuration.md#-local-telemetry-queries)

## Response work after repository admission

The query repository releases admission when it returns a page. The API and
MVC callers then convert, encode or render that page. The result limit counts
rows, so repeated resource and scope data can still produce a large response.

The owner deferred response-byte budgeting and extending admission through
response completion. Treat these as unresolved resource-policy decisions when
reviewing or changing the query path.
[Query review](https://github.com/alexfalkowski/einblick/pull/30#pullrequestreview-5990925769) · [MVC follow-up](https://github.com/alexfalkowski/einblick/pull/32#pullrequestreview-5997163742)
