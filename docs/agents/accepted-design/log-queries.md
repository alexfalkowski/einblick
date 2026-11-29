# Accepted design for log queries

These entries are part of the [accepted-design index](../accepted-design.md).

## Browser appearance

Use the existing light palette by default. Apply the dark palette through CSS
`prefers-color-scheme` so the open page follows changes to the browser’s
appearance preference. Set `color-scheme` so native controls match.
[Frontend requirements](../../requirements.md#86-embedded-frontend)

## Browser time selection and refresh

The Logs page opens on the last hour, capped by the configured query limit.
For rolling selections, the address bar keeps the duration so reloads start
a fresh search up to now, including after paging. Pagination and investigation
actions can use the exact
applied bounds. Apply the shared controls on every time-filtered view.
Use compact labels for duration presets, including `3d` and `7d` for days.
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

Load the activity chart and total on page entry. Explicit searches and timed
refreshes return the rows, chart and count in one response using the same
DuckDB snapshot and retention cutoff. Paging keeps the existing chart and count.
Show the exact count on the right of the chart heading. Stack it below the
heading when space is tight. Show **Partial range** beside the chart heading
when local retention trims the displayed results.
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
selected interval while dragging. For minute-sized or larger buckets, show
the enclosing minutes. Round finer buckets to the nearest second, respecting
UTC offset changes.
Searches from the chart use exact bounds. On page entry, show **Updating
count…** while activity loads. Replace that message with the total or **Match
count unavailable** when the activity request finishes. Offer a chart retry
if its initial load fails. Cancel any pending standalone chart request when a
successful refresh replaces the displayed results.
Offer **Clear filters** in the filtered empty state and keep the applied range.

Keep the chart, match count and search status areas in the layout while their
contents update. Keep Search and Auto-refresh available, give the latest
submitted search priority and skip timed refreshes while a search or activity
request is active. Turning Auto-refresh off discards any timed update waiting
to be displayed. If either query fails during an update, keep the last
displayed rows and chart. Keep the failure banner to the error reason and
**Try again**, which reruns the search and chart queries for the update.

## Search sources

The query API and the Logs page both read local DuckDB.
[ListLogs protobuf contract](../../../api/einblick/v1/service.proto)

## Local retention boundary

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

Allow one active local search across log pages and activity queries. The
request deadline includes admission waits and SQL execution. A synchronized
refresh uses one admission and deadline for both reads.
[Query configuration](../../configuration.md#-recent-log-queries)

## Response work after repository admission

The query repository releases admission when it returns a page. The API and
MVC callers then convert, encode or render that page. The result limit counts
rows, so repeated resource and scope data can still produce a large response.

The owner deferred response-byte budgeting and extending admission through
response completion. Treat these as unresolved resource-policy decisions when
reviewing or changing the query path.
[Query review](https://github.com/alexfalkowski/einblick/pull/30#pullrequestreview-5990925769) · [MVC follow-up](https://github.com/alexfalkowski/einblick/pull/32#pullrequestreview-5997163742)
