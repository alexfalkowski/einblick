# 📊 Dashboard improvements

[← Back to README](../README.md) · [Product and design](development.md#-product-and-design)

In [Building dashboards for operational visibility](https://builder.aws.com/content/3Ev2iw3R3ahQOM8BT4OUR0WP51z/building-dashboards-for-operational-visibility),
John O’Shea describes how Amazon designs dashboards around decisions operators
make during incidents. For Einblick, **can an operator assess customer impact,
investigate the cause and verify recovery?**

## 🔎 What to keep

- Put inbound traffic, errors and latency first on the
  [Metrics dashboard](queries.md#-view-service-metrics-in-the-browser).
  Show both the share of requests that failed and failures per minute.
- Keep charts easy to compare with a shared time axis and deployment markers.
  Use tooltips to explain readings and distinguish zero, missing, stale and
  partial data.
- Preserve the service, instance, protocol and time range when moving
  [from a chart to Logs or Traces](queries.md#-investigate-a-request-across-signals).

## 📈 Can we see short incidents in Metrics?

The default one-hour view uses five-minute buckets. Suppose a service handles
100 requests each minute and returns 50 server errors in one minute, with
none in the other four. With complete readings, **Error share** shows 10%
for those five minutes. A one-minute bucket would show the 50% spike.

Einblick [limits charts to 60 buckets](../internal/storage/query/activity.go)
and leaves room for a partial first bucket. The table compares full bucket
widths for unclipped ranges with examples from the AWS article above.

| Time range | Einblick | AWS example |
| --- | --- | --- |
| 1 hour | 5 minutes | 1 minute |
| 3 hours | 5 minutes | 1 minute |
| 12 hours | 15 minutes | 1 minute |
| 24 hours | 1 hour | 5 minutes |
| 3 days | 6 hours | 5 minutes |
| 7 days | 6 hours | 1 hour |

Start by comparing the same hour of telemetry at one-minute and five-minute
resolution. Check whether the collection frequency supports finer detail and
whether operators can identify the start and end of a spike more easily.
Measure query time and browser rendering cost before changing the bucket limit.

## 🧭 Proposed Operation picker for Traces

[Traces](queries.md#-search-and-look-up-traces) requires an exact name to
filter by **Operation**. An operator investigating a spike may have to page
through results to find that name.

Give **Operation** a searchable picker like **Instance ID**. Suggest distinct
root span names recorded across the full selected time range for the applied
service, instance and protocol. For example, typing `orders` could suggest
`POST /orders`. Keep exact matching when the operator selects a suggestion
or enters a full name. Clearing the field should preserve the other filters.

Sampling can omit operations. The suggestions show what Einblick observed
and cannot establish which operation had the highest failure rate.

## 📝 How to decide after an incident

Replay the incident using the same service and fixed time range. Ask an
operator who did not build the dashboard to walk through these questions.

1. When did requests start failing or slowing down, and how much traffic was affected?
2. Which operation was affected most?
3. Could we isolate an instance or dependency and inspect related logs or traces?
4. What changed around the same time?
5. When did the service recover, and was there enough telemetry to tell?

Record where the operator had to guess, repeat a search or leave Einblick.
Use that evidence to choose the smallest useful improvement. Also look for
charts that can be simplified or removed.
