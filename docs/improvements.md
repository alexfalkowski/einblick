# 📊 Dashboard improvements

[← Back to README](../README.md) · [Product and design](development.md#-product-and-design)

**Research for discussion.** These ideas are open for review. The
[requirements](requirements.md) and [accepted design](agents/accepted-design.md)
describe the decisions already made.

In [Building dashboards for operational visibility](https://builder.aws.com/content/3Ev2iw3R3ahQOM8BT4OUR0WP51z/building-dashboards-for-operational-visibility),
John O’Shea describes how Amazon designs dashboards around the decisions
operators make during incidents. For Einblick, the most useful question is
**how quickly can an operator get from a visible symptom to the requests,
instances and changes worth investigating?**

## 🔎 What to keep

The [Metrics dashboard](queries.md#-view-service-metrics-in-the-browser)
already puts inbound requests ahead of dependencies and system resources.
Each HTTP panel shows Request rate, Error share, Duration and Failed requests.
The other panels follow the same order for calls and operations. Operators can
compare the fraction failing with failures per minute and toggle individual
percentiles when a long tail makes typical duration hard to read.

The [Events drawer](queries.md#-browse-deployment-history-in-the-browser)
opens Metrics for a configured service over the exact search interval.

Keep the shared time axis, deployment markers, explanatory tooltips and
distinct states for zero, missing, stale and partial readings. Preserve the
[path from a chart to Logs and Traces](queries.md#-investigate-a-request-across-signals)
with the selected service, instance, protocol and time range.

## 🧭 Suggested priorities

Start with instance attribution. It would answer a question raised by an
existing chart and reuse the instance picker. Operation breakdowns could
uncover problems hidden by service totals, but depend on the dimensions
applications export. Deployment comparisons need a fair way to choose the
two intervals.

These are initial estimates of value and effort. Incident reviews can help
decide which ideas deserve a feature proposal.

| Priority | Improvement | Operator value | Estimated effort |
| --- | --- | --- | --- |
| 1 | Identify the instance behind a reading | Very high | Medium |
| 2 | Break requests down by operation | Very high | High |
| 3 | Compare service behavior around a deployment | Very high | Medium to high |
| 4 | Show telemetry freshness | High | Medium |
| 5 | Show known resource limits | Medium | Medium |
| 6 | Summarize inbound traffic and failures | Medium | Medium |

### 1. Which instance reported the spike?

The [service overview](agents/accepted-design/telemetry.md) shows the highest
per-instance Go memory use in each bucket. Two adjacent peaks can come from
different instances. Today the operator can select instances one at a time
to find out which reported each peak.

Show the reporting instance alongside the value in the bucket popup. For
example, an operator inspecting **847 MiB on web-7f8b9** could select
**View instance** to isolate that instance over the same interval.

Start with Go memory and check how often the source is identifiable. Decide
how to present ties and missing IDs before extending this to CPU, GC pauses,
pool utilization or filesystem readings. Sums across instances have no
single reporter.

### 2. Which operation is affected?

A busy, healthy route can hide failures on a quieter route. In this
illustrative minute, the service-wide error percentage hides the scale of
the problem for customers placing orders.

| HTTP route | Requests | 5xx responses | 5xx share |
| --- | ---: | ---: | ---: |
| `GET /products` | 12,000 | 0 | 0% |
| `POST /orders` | 120 | 41 | 34.17% |
| **All routes** | **12,120** | **41** | **0.34%** |

Explore an expandable breakdown beneath a request panel. Start with HTTP
method and route template or gRPC service and method. Other candidates are
outbound destinations, SQL operations and Redis commands.

Check representative go-service metrics for the available dimensions, the
number of distinct values and the cost of grouping them. Use request metrics
for rates and percentages. Sampled traces can illustrate individual failures.

### 3. What changed around a deployment?

Selecting a deployment marker could compare equal intervals before and after
the event. Show the exact bounds, environment, artifact and coverage alongside
the readings. An illustrative comparison might look like this.

| HTTP measure | Before | After |
| --- | ---: | ---: |
| Request rate | 1,240 req/min | 1,265 req/min |
| 5xx share | 0.12% | 2.41% |
| Duration p95 | 84 ms | 231 ms |

Decide how to choose the intervals and handle nearby deployments, rollbacks
and incomplete data. Compute each interval’s p95 from compatible histograms.
Deployment markers apply to the whole service. Check whether telemetry can
isolate the event’s environment before attributing the readings to it.
Timing alone cannot establish that a deployment caused a change.

### 4. How recent is the telemetry?

Show when the last metric sample, log record or span arrived for the selected
service. A quiet application, sampled traces and delayed delivery can all
leave gaps. A timestamp alone cannot establish service health.

Decide whether operators need event time, receipt time or both. For a
historical search, distinguish the latest observation in the selected
interval from the latest arrival now.

### 5. How close is the resource to its limit?

Explore showing a reported SQL connection limit or filesystem capacity
alongside usage for the same pool or device. Check that the readings share
the same units, source and time interval. A limit from one pool would be
misleading beside connections summed across several pools.

Consider CPU quotas and container memory limits only where applications
report them. New warning thresholds or service objectives would need a
separate owner decision.

### 6. What should an operator see first?

Try compact summary cards above Inbound with request rate, server error
percentage, p95 duration and failed requests per minute. Keep HTTP 4xx and 5xx separate.
Label the time interval and preserve the existing rules for partial coverage
and zero traffic.

Compare the cards with the existing first row on a laptop. Keep them only
if operators can judge impact faster without losing sight of the trend.

## 🔍 Other ideas to explore

### How does one instance compare with its peers?

Identifying the source of a peak answers which instance reported it.
A comparison table could show whether that instance behaved differently
from its peers. For the same chart bucket, show one row per instance with
Go memory, goroutines and allocations per minute. Let operators select a
row to inspect that instance over the current time range.

Check whether the table helps distinguish an isolated spike from a
service-wide increase, especially when instances start or stop reporting
during the interval. Keep missing readings distinct from zero.

### Which requests were slow during the spike?

Show recent slow traces alongside the request charts for the selected
service, instance, protocol and interval. Include the operation, protocol,
duration and status. Let operators open a trace waterfall or continue to
[Traces](queries.md#-search-and-look-up-traces) with the same filters.

Compare listing the longest sampled requests in the interval with showing
the most recent requests above a duration selected by the operator. Label
the sample clearly so readers can distinguish individual examples from
the full request distribution.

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

Keep the focus on ready-made dashboards. Leave dashboard authoring, alert
delivery, automatic anomaly detection, health scores and long-term forecasting
outside this proposal. Retain local time with explicit offsets and share
fixed intervals across time zones.
