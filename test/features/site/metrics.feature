@site @metrics
Feature: Open the Metrics page for a configured service

  Scenario: Show the panels for each configured service
    Given runtime metrics have been reported by "web, grpc-only, bezeichner, worker"
    When I open Metrics for the configured services
    Then each service should show the configured server panels and runtime context
    And switching from "web" to "grpc-only" should change the hourly chart buckets from 60 to 120 seconds
    And the service picker should follow configuration order and select the first service by default

  Scenario: Open a gRPC investigation for an HTTP-only service
    Given runtime metrics have been reported by "web"
    When I open a Metrics link for "web" with protocol "grpc"
    Then the dashboard should offer runtime context without a server panel

  Scenario Outline: Reject an investigation link with an unsupported protocol
    When I open a <view> link for "web" with protocol "smtp"
    Then the investigation link should report an invalid request

    Examples:
      | view    |
      | Metrics |
      | Logs    |
      | Traces  |

  @dashboard
  Scenario: Read traffic, latency and errors across a worker replacement
    Given a service replaces its workers during traffic and reports zero then stale goroutine counts
    When I open its fixed-range Metrics page
    Then Metrics should show pooled duration, traffic and failure volume in their display units
    And Error share should show these readings before and after the replacement
      | panel       | before                       | after                        |
      | HTTP server | HTTP 4xx 0 % · HTTP 5xx 50 % | HTTP 4xx 50 % · HTTP 5xx 0 % |
      | gRPC server | gRPC non-OK 50 %             | gRPC non-OK 50 %             |
      | HTTP client | 60 %                         | 60 %                         |
      | gRPC client | 33.33 %                      | 33.33 %                      |
      | SQL         | 25 %                         | 25 %                         |
      | Redis       | 20 %                         | 20 %                         |
    And the goroutine chart should show zero and stale as distinct states

  @dashboard
  Scenario: Retire a worker when its replacement reuses the instance ID in another namespace
    Given replacement workers reuse the original instance IDs in a new service namespace
    When I open its fixed-range Metrics page
    Then Error share should show these readings before and after the replacement
      | panel       | before                       | after                        |
      | HTTP server | HTTP 4xx 0 % · HTTP 5xx 50 % | HTTP 4xx 50 % · HTTP 5xx 0 % |

  @dashboard
  Scenario: Keep gaps after workers without instance IDs stop reporting
    Given the service replaces workers that reported without instance IDs
    When I open its fixed-range Metrics page
    Then Error share should show these readings before and after the replacement
      | panel       | before                       | after            |
      | HTTP server | HTTP 4xx 0 % · HTTP 5xx 50 % | Partial coverage |
      | gRPC server | gRPC non-OK 50 %             | Partial coverage |

  @dashboard
  Scenario Outline: Keep earlier error percentages when a new HTTP status appears
    Given a worker first reports HTTP 500 in a later <temporality> histogram but has reported gRPC failures before the range
    When I open its fixed-range Metrics page
    Then HTTP should show complete readings before the first failure and include it afterwards
    And missing readings from established HTTP and gRPC series should leave gaps in Error share

    Examples:
      | temporality |
      | cumulative  |
      | delta       |

  @dashboard
  Scenario: Inspect deployments on Metrics charts
    Given the dashboard service reports runtime, request and custom metrics
    And these deployments occurred around the Metrics range:
      | offset      | action     | service   | environment | version |
      | 0           | deployed   | selected  | staging     | 1.0.0   |
      | 1.950000000 | upgraded   | selected  | production  | 1.1.0   |
      | 2.000000001 | upgraded   | selected  | production  | 2.0.0   |
      | 2.000000001 | rolledback | selected  | production  | 1.0.1   |
      | 2.000000001 | deployed   | unrelated | production  | 3.0.0   |
      | 2.050000000 | upgraded   | selected  | production  | 1.0.2   |
      | 5           | upgraded   | selected  | production  | 4.0.0   |
    When I open and narrow Metrics for worker instance "worker-a" with a result limit of 1
    Then the HTML charts should expose the deployments and keep their bucket actions
    And the refreshed charts should show only the overlapping deployments

  @dashboard
  Scenario: Show only deployments within the retained Metrics range
    Given the dashboard service reports metrics across the retention cutoff
    And these deployments occurred around the Metrics range:
      | offset | action   | service  | environment | version |
      | 0      | deployed | selected | staging     | 1.0.0   |
      | 600    | upgraded | selected | production  | 2.0.0   |
    When I open its fixed-range Metrics page
    Then the partial Metrics charts should show only the retained deployment

  Scenario Outline: Inspect readings and gaps across the worker's charts
    Given a worker reported allocations a few minutes ago
    When I view the worker's Metrics with the "<preset>" preset
    Then every chart should cover <minutes> minutes in <seconds>-second buckets clipped to the selected range
    And the charts should leave gaps unlabeled and identify empty buckets on inspection

    @worker_dashboard
    Examples: One-second exports
      | preset | minutes | seconds |
      | 15m    | 15      | 60      |
      | 1h     | 60      | 60      |
      | 3h     | 180     | 300     |

    @two_minute_worker
    Examples: Two-minute exports
      | preset | minutes | seconds |
      | 15m    | 15      | 120     |
      | 1h     | 60      | 120     |
      | 3h     | 180     | 300     |

  @two_minute_worker
  Scenario: Keep consecutive allocation readings together and leave a gap for a missed export
    Given a worker reported allocations every two minutes and missed its fourth export
    When I open its fixed-range Metrics page
    Then the allocation chart should show two consecutive rates, a gap and another rate

  @dashboard
  Scenario: View a range without any dashboard readings
    Given the dashboard service reports runtime, request and custom metrics
    When I view its Metrics before the first reading
    Then I should see one empty result beneath the Metrics filters

  @dashboard
  Scenario: Narrow request rates to a selected instance
    Given the dashboard service reports runtime, request and custom metrics
    When I open its Metrics page for instance "worker-a"
    Then Metrics should show the rates for only the selected instance

  @dashboard
  Scenario: Distinguish allocation readings from buckets without a usable rate
    Given the dashboard service reports runtime, request and custom metrics
    When I open its Metrics page for instance "worker-a"
    Then the allocation chart should show readings and gaps when inspecting a bucket
    And the chart tooltips should explain the readings by instance

  @dashboard
  Scenario: Read small allocation changes for a runtime instance without JavaScript
    Given a service reports large allocation counts as integers and doubles
    When I open its Metrics page for instance "worker-allocations-0001"
    Then the allocation chart should show the small increases and the measured zero
    And the instance suggestions should include the full ID "worker-allocations-0001"

  @dashboard
  Scenario Outline: Read localized allocation rates without rounding the plotted values
    Given an instance reports allocation rates from a small fraction to a very large finite rate
    When I open its fixed-range Metrics page in "<language>"
    Then the allocation chart should label the plotted rates as "<small>", "<medium>", "<large>" and "<extreme>"

    Examples:
      | language | small  | medium | large   | extreme        |
      | en       | <0.001 | 10,000 | 740,700 | >9 quintillion |
      | de       | <0,001 | 10.000 | 740.700 | >9 Trillionen  |
      | es       | <0,001 | 10.000 | 740.700 | >9 trillones   |

  Scenario: Include every reporting instance and mount when the result limit is one
    Given two workers report Go runtime metrics and filesystem readings
    When I open Metrics with a result limit of 1
    Then the runtime overview should explain peak levels, total allocation rate and coverage
    And Filesystem should identify the mounts and show these bucket readings
      | chart       | /data          | /work           |
      | Utilization | 75 %           | 20 %            |
      | Available   | 5 GiB          | 8 GiB           |
      | Consumption | 61,440 MiB/min | -61,440 MiB/min |
      | Capacity    | 22 GiB         | 12 GiB          |
    And the used-only sample for "/data" at second 4 should leave utilization unavailable

  @dashboard
  Scenario: Distinguish runtime reporters that share an instance ID across namespaces
    Given two service namespaces report 6 and 12 goroutines under the same instance ID
    When I open its fixed-range Metrics page
    Then the runtime charts should show 12 goroutines and 300 allocations per minute

  @dashboard
  Scenario: Keep both namespaces when filtering by a shared instance ID
    Given two service namespaces report 6 and 12 goroutines under the same instance ID
    When I open its Metrics page for instance "worker-a"
    Then the runtime charts should show 12 goroutines and 300 allocations per minute
    And the instance suggestions should include the full ID "worker-a"

  @dashboard
  Scenario: Distinguish runtime reporters without an instance ID
    Given two hosts report runtime levels without instance IDs
    When I open its fixed-range Metrics page
    Then the goroutine overview should show the busiest host and offer no instance IDs

  @dashboard
  Scenario: Find an instance reporting at the last OTLP timestamp
    Given a worker reports an allocation at the last OTLP timestamp
    When I open its Metrics page for instance "worker-allocations-0001"
    Then the instance suggestions should include the full ID "worker-allocations-0001"

  Scenario: Follow a persistent volume across a rollout
    Given two pods report the same persistent mount before and after a rollout handoff
    When I open Metrics with a result limit of 2
    Then Filesystem should show one series for "/data" across the rollout
    And the used-only sample for "/data" at second 4 should leave utilization unavailable

  @dashboard
  Scenario: Keep volumes from different hosts separate when instance IDs are absent
    Given two hosts without instance IDs report the same mount and device name during a handoff
    When I open its fixed-range Metrics page
    Then Filesystem should show one series for "/data" across the rollout

  @worker_dashboard
  Scenario: Narrow filesystem charts to one instance
    Given a worker reports filesystem capacity and usage
    When I open Metrics for filesystem instance "worker-b"
    Then Filesystem should show only the mounts for "worker-b"

  @dashboard
  Scenario: Compare system readings without combining reporters' CPU time and network totals
    Given two workers report delta and cumulative host counters and cumulative GC pauses
    When I open Metrics from second 0 to second 6 of the reported readings
    Then the Host charts should show these bucket readings
      | second | Process CPU | Host CPU          | Available RAM | Network                                    |
      | 0      | 2.5 cores   | Value unavailable | 4 GiB         | Value unavailable                          |
      | 1      | 2.5 cores   | 75 %              | 4 GiB         | Receive 180 MiB/min · Transmit 120 MiB/min |
    And the GC pause chart should show these bucket readings
      | second | p95                       |
      | 1      | 9.75 ms                   |
      | 2      | 9.75 ms                   |
      | 3      | 4.8 ms · Partial coverage |
      | 4      | No samples                |
      | 5      | 4.8 ms                    |

  @dashboard
  Scenario: Show cumulative host counters and GC pauses for worker B
    Given two workers report delta and cumulative host counters and cumulative GC pauses
    When I open its Metrics page for instance "worker-b"
    Then the Host charts should show these bucket readings
      | second | Process CPU | Host CPU          | Available RAM | Network                                   |
      | 1      | 2.5 cores   | 75 %              | 4 GiB         | Receive 180 MiB/min · Transmit 60 MiB/min |
      | 2      | No samples  | Value unavailable | No samples    | Value unavailable                         |
      | 3      | No samples  | 50 %              | No samples    | Receive 120 MiB/min · Transmit 60 MiB/min |
    And the GC pause chart should show these bucket readings
      | second | p95        |
      | 1      | 4.8 ms     |
      | 2      | No samples |

  @dashboard
  Scenario: Show host readings for worker A without mixing in worker B
    Given two workers report delta and cumulative host counters and cumulative GC pauses
    When I open its Metrics page for instance "worker-a"
    Then the Host charts should show these bucket readings
      | second | Process CPU | Host CPU          | Available RAM | Network                                   |
      | 1      | 1.5 cores   | 50 %              | 8 GiB         | Receive 60 MiB/min · Transmit 120 MiB/min |
      | 4      | No samples  | Value unavailable | No samples    | Value unavailable                         |
      | 5      | No samples  | 25 %              | No samples    | Receive 180 MiB/min · Transmit 60 MiB/min |

  @worker_dashboard
  Scenario: Compare a worker to the overview in one bucket
    Given workers report metrics now and at an earlier time
    When I select and clear the suggestion for "worker-b" on a fixed-range Metrics page
    Then the suggestions should show the instances that reported in the fixed range
    And selecting and clearing "worker-b" should preserve the protocol and interval
    And one bucket should show 300, 180 and 300 allocations per minute across those selections

  @worker_dashboard
  Scenario: Select an instance from a rolling time range
    Given workers report metrics now and at an earlier time
    When I select and clear the suggestion for "worker-b" on a rolling-range Metrics page
    Then the suggestions should show the instances that reported in the rolling range
    And selecting and clearing "worker-b" should preserve the protocol and interval

  @dashboard
  Scenario: Show mounts with capacity or usage measurements
    Given the first instance reports only reserved space and overflow, and another reports mount capacity and usage
    When I open its fixed-range Metrics page
    Then Filesystem should show "/data" with "42 GiB" total capacity

  Scenario: Identify a mount reporting usage without capacity
    Given a worker reports only used and free space for its work mount
    When I open Metrics with a result limit of 1
    Then Filesystem should show "/work" with "8 GiB" available space

  @dashboard
  Scenario Outline: Follow space consumption across rapid collections, a resize and a reporter handoff
    Given workers report filesystem resizes and a mount handoff as "<layout>"
    When I open Metrics from second 0 to second 10 of the reported readings
    Then the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 0      | 122,880 |
      | 1      | gap     |
      | 2      | 61,440  |
      | 3      | gap     |
      | 4      | 61,440  |
      | 5      | gap     |
      | 6      | gap     |
      | 7      | gap     |
      | 8      | gap     |
      | 9      | 61,440  |
    And the space consumption chart for "/resize" should show these readings
      | second | MiB/min |
      | 0      | gap     |
      | 1      | 61,440  |
      | 2      | gap     |
      | 3      | 61,440  |

    Examples:
      | layout                      |
      | one batch                   |
      | separate instruments        |
      | first free point separately |

  @dashboard
  Scenario Outline: Calculate consumption for a one-second interval with a preceding sample
    Given workers report filesystem resizes and a mount handoff as "<layout>"
    When I open Metrics from second 4 to second 5 of the reported readings
    Then the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 4      | 61,440  |

    Examples:
      | layout                      |
      | one batch                   |
      | separate instruments        |
      | first free point separately |

  @dashboard
  Scenario Outline: Leave consumption unavailable across a reporter handoff
    Given workers report filesystem resizes and a mount handoff as "<layout>"
    When I open Metrics from second 7 to second 8 of the reported readings
    Then the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 7      | gap     |

    Examples:
      | layout                      |
      | one batch                   |
      | separate instruments        |
      | first free point separately |

  @dashboard
  Scenario: Inspect consumption while a resized mount's limit request is still pending
    Given a worker has sent usage for a resized mount and its limit request is pending
    When I open Metrics from second 0 to second 4 of the reported readings
    Then the available space for "/data" at second 2 should be 12 GiB
    And the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 1      | 61,440  |
      | 2      | gap     |

  @dashboard
  Scenario: Show the new capacity when the delayed limit arrives
    Given the resized mount has received its delayed limit
    When I open Metrics from second 0 to second 4 of the reported readings
    Then Filesystem should show "/data" with "13 GiB" total capacity
    And the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 2      | gap     |

  @dashboard
  Scenario: Resume consumption after the next complete collection
    Given the resized mount has received its delayed limit
    And the worker has sent the next complete filesystem collection
    When I open Metrics from second 0 to second 4 of the reported readings
    Then the space consumption chart for "/data" should show these readings
      | second | MiB/min |
      | 2      | gap     |
      | 3      | 61,440  |

  @dashboard
  Scenario: Compare SQL and Redis operations and connection pools
    Given a service reports SQL and Redis client metrics
    When I open its fixed-range Metrics page
    Then the client panels should show these readings
      | client | p50 ms | p95 ms | p99 ms | ops/min | error share | failures/min |
      | SQL    | 7.5    | 9.75   | 9.95   | 240     | 25 %        | 60           |
      | Redis  | 15     | 19.5   | 19.9   | 300     | 20 %        | 60           |
    And the pool panels should show these readings
      | client | total | idle | in use | waits/min | average wait | utilization or timeouts |
      | SQL    | 3     | 1    | 2      | 240       | 3 ms         | 25 %                    |
      | Redis  | 7     | 3    | 4      | 120       | 6 ms         | 60 timeouts/min         |

  @worker_dashboard
  Scenario Outline: Compare named connection pools across periodic collections from one worker
    Given a worker sends SQL and Redis pool collections as "<layout>" with stale readings from one SQL pool
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                         |
      | 1      | SQL    | Open connections | Total 9 connections · Idle 2 connections · In use 7 connections |
      | 1      | SQL    | Connection waits | 240 waits/min                                                   |
      | 1      | SQL    | Average wait     | 5 ms                                                            |
      | 1      | SQL    | Pool utilization | 80 %                                                            |
      | 1      | Redis  | Open connections | Total 8 connections · Idle 3 connections · In use 5 connections |
      | 1      | Redis  | Connection waits | 300 waits/min                                                   |
      | 1      | Redis  | Average wait     | 4 ms                                                            |
      | 1      | Redis  | Pool timeouts    | 60 timeouts/min                                                 |
      | 2      | SQL    | Average wait     | 2 ms · Partial coverage                                         |
      | 2      | SQL    | Pool utilization | 25 % · Partial coverage                                         |

    Examples:
      | layout               |
      | separate collections |
      | one batch            |
      | separate instruments |

  @worker_dashboard
  Scenario Outline: Show partial coverage when the pool query omits the first sample
    Given a worker sends SQL and Redis pool collections as "<layout>" with stale readings from one SQL pool
    When I open Metrics from second 1 to second 61 of the reported readings
    Then the pool charts should show these bucket readings
      | second | client | chart        | reading                 |
      | 1      | SQL    | Average wait | 5 ms · Partial coverage |

    Examples:
      | layout               |
      | separate collections |
      | one batch            |
      | separate instruments |

  @worker_dashboard
  Scenario: Mark missing SQL pool wait data where the pool reports connections
    Given a worker sends pool collections with beta missing its "count and duration"
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                         |
      | 1      | SQL    | Open connections | Total 9 connections · Idle 2 connections · In use 7 connections |
      | 1      | SQL    | Connection waits | 180 waits/min · Partial coverage                                |
      | 1      | SQL    | Average wait     | 2 ms · Partial coverage                                         |
      | 3      | SQL    | Connection waits | 180 waits/min                                                   |
      | 3      | SQL    | Average wait     | 2 ms                                                            |

  @worker_dashboard
  Scenario Outline: Show partial coverage for missing SQL pool wait readings
    Given a worker sends pool collections with <pool> missing its "<readings>"
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                         |
      | 1      | SQL    | Open connections | Total 9 connections · Idle 2 connections · In use 7 connections |
      | 1      | SQL    | Connection waits | <wait rate>                                                     |
      | 1      | SQL    | Average wait     | <average wait>                                                  |

    Examples:
      | pool  | readings           | wait rate                        | average wait             |
      | alpha | count and duration | 60 waits/min · Partial coverage  | 14 ms · Partial coverage |
      | beta  | duration           | 240 waits/min                    | 2 ms · Partial coverage  |
      | beta  | count              | 180 waits/min · Partial coverage | 2 ms · Partial coverage  |

  @worker_dashboard
  Scenario Outline: Keep wait intervals from separate collections unpaired
    Given a SQL pool sends a common wait snapshot then a count at <count ms> ms and a duration at 2000 ms in one request
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading           |
      | 1      | SQL    | Connection waits | <wait rate>       |
      | 1      | SQL    | Average wait     | Value unavailable |
      | 2      | SQL    | Average wait     | Value unavailable |

    Examples:
      | count ms | wait rate       |
      | 1000     | 60 waits/min    |
      | 1010     | 59.41 waits/min |

  @worker_dashboard
  Scenario: Show only the latest Redis connection snapshot from each reporting pool
    Given a Redis pool reports an incomplete connection snapshot and a second pool reports only timeouts
    When I open Metrics from second 0 to second 3 of the reported readings
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                                             |
      | 0      | Redis  | Open connections | Total 10 connections · Idle 3 connections · In use 7 connections · Partial coverage |
      | 1      | Redis  | Open connections | Total 1 connections · Idle 1 connections · Partial coverage                         |
      | 2      | Redis  | Open connections | No samples                                                                          |

  @worker_dashboard
  Scenario: Include elapsed waits from idle pools and mark a missed collection
    Given two SQL pools report completed waits and only one reports its next collection
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                         |
      | 1      | SQL    | Open connections | Total 9 connections · Idle 2 connections · In use 7 connections |
      | 1      | SQL    | Average wait     | 110 ms                                                          |
      | 2      | SQL    | Average wait     | 10 ms · Partial coverage                                        |
      | 2      | SQL    | Pool utilization | 25 % · Partial coverage                                         |

  @worker_dashboard
  Scenario: Show incomplete pool coverage when the SDK drops pool attributes
    Given named pools report connections, waits and timeouts alongside SDK overflow
    When I open its fixed-range Metrics page
    Then the pool charts should show these bucket readings
      | second | client | chart            | reading                                                                            |
      | 1      | SQL    | Open connections | Total 9 connections · Idle 2 connections · In use 7 connections · Partial coverage |
      | 1      | SQL    | Pool utilization | 80 % · Partial coverage                                                            |
      | 1      | SQL    | Connection waits | 60 waits/min · Partial coverage                                                    |
      | 1      | SQL    | Average wait     | 110 ms · Partial coverage                                                          |
      | 1      | Redis  | Pool timeouts    | 180 timeouts/min · Partial coverage                                                |
      | 2      | Redis  | Pool timeouts    | 120 timeouts/min                                                                   |
      | 3      | SQL    | Connection waits | No samples                                                                         |
      | 3      | SQL    | Average wait     | Value unavailable                                                                  |

  @dashboard
  Scenario: Inspect a SQL pool before the first operation
    Given a service reports SQL and Redis client metrics
    When I open Metrics for the interval with only a SQL pool reading
    Then SQL should show four empty request charts and a pool reading of 0 connections

  @dashboard
  Scenario: Read fast requests through a counter reset while another instance stays idle
    Given a busy and an idle instance report request durations using different histogram boundaries
    When I open its fixed-range Metrics page
    Then HTTP and gRPC should show 120 observed calls per minute and latency within the first 5 ms bucket
    And gRPC should show unavailable error share and failed calls when no status was reported

  @dashboard
  Scenario: Display observed zero traffic for an idle instance
    Given a busy and an idle instance report request durations using different histogram boundaries
    When I open its Metrics page for instance "idle"
    Then idle request charts should show zero traffic and failures, an error share baseline and a duration gap
    And the idle HTTP rate should show zero in all three reporting buckets
    And the request charts should show gaps after the last report

  @dashboard
  Scenario: Keep a partial zero rate when narrowing to a single HTTP bucket
    Given a worker reports HTTP 200 and 500 counts, then only an unchanged HTTP 200 count
    When I narrow the HTTP request rate for instance "worker-a" to second 4
    Then the zero HTTP rate should show partial coverage before and after narrowing

  @dashboard
  Scenario: Exclude retired workers when narrowing to their replacements in another namespace
    Given replacement workers reuse the original instance IDs in a new service namespace
    When I open Metrics from second 6 to second 7 of the reported readings
    Then the selected HTTP bucket should show "HTTP 4xx 50 % · HTTP 5xx 0 %" for Error share

  @dashboard
  Scenario: Keep earlier anonymous series in coverage when narrowing to their replacements
    Given the service replaces workers that reported without instance IDs
    When I open Metrics from second 6 to second 7 of the reported readings
    Then the selected HTTP bucket should show "Partial coverage" for Error share

  @dashboard
  Scenario: Keep the idle indication when duration histogram boundaries change
    Given an idle worker changes its gRPC duration histogram boundaries
    When I open its Metrics page for instance "idle"
    Then idle request charts should show zero traffic and failures, an error share baseline and a duration gap

  @dashboard
  Scenario: Read a cumulative histogram whose first interval starts outside retention
    Given request histograms started before retention without a retained predecessor
    When I open its Metrics page for instance "busy"
    Then gRPC should show the usable interval with partial rate and latency coverage

  @dashboard
  Scenario: Read a request rate when one cumulative histogram bucket decreases
    Given a gRPC histogram reports more calls but fewer in its fastest bucket than its retained predecessor
    When I open its Metrics page for instance "busy"
    Then the affected gRPC bucket should show 30 calls per minute and unavailable latency

  @worker_dashboard
  Scenario: Compare outbound calls for a worker without a server panel
    Given a worker reports outbound HTTP and gRPC metrics
    When I open HTTP-filtered Metrics for worker instance "worker-a"
    Then Outbound should show four charts for each client with these readings
      | client      | unit      | traffic       | error share      | duration   | failure volume                 |
      | HTTP client | req/min   | 360 req/min   | Partial coverage | p99 198 ms | 180 req/min · Partial coverage |
      | gRPC client | calls/min | 180 calls/min | 33.33 %          | p99 198 ms | 60 calls/min                   |

  @worker_dashboard
  Scenario: Keep partial gRPC coverage without bringing back an earlier HTTP client panel
    Given a worker reports outbound HTTP and gRPC metrics
    When I open Metrics from second 3 to second 4 of the reported readings
    Then Outbound should show four charts for each client with these readings
      | client      | unit      | traffic                          | error share      | duration   | failure volume                 |
      | gRPC client | calls/min | 120 calls/min · Partial coverage | Partial coverage | p99 198 ms | 0 calls/min · Partial coverage |

  @dashboard
  Scenario: SQL operation totals include observations with unknown outcomes
    Given a service reports SQL operations with overflowed attributes
    When I open its fixed-range Metrics page
    Then SQL traffic and latency should include overflow while error coverage distinguishes unknown and partial outcomes

  @dashboard
  Scenario: Inspect an exact time bucket for one runtime instance
    Given the dashboard service reports runtime, request and custom metrics
    When I open an observed runtime bucket for instance "worker-a"
    Then the selected interval and instance should carry through to its readings

  @dashboard
  Scenario: Keep an instance's gRPC bucket selected across Logs and Traces
    Given a service reports correlated telemetry and requests from other sources
    When I follow the gRPC bucket for instance "worker-a" through Logs to Traces
    Then the bucket should link to Logs and Traces for the selected service, instance, protocol and interval
    And only the selected gRPC request and its root span should appear

  @dashboard
  Scenario: Return to the same Metrics interval from a trace's related logs
    Given I followed the gRPC bucket for instance "worker-a" to Logs
    When I follow the log's trace through related logs back to Metrics
    Then the waterfall should include the downstream span and keep the investigation filters
    And I should see only the selected gRPC request for that trace
    And I should see the gRPC dashboard for the selected worker and interval

  @dashboard
  Scenario: Clearing the protocol reveals all requests from the selected instance
    Given I followed the gRPC bucket for instance "worker-a" to Logs
    When I clear the protocol on the original log search
    Then all protocols should include the instance's unclassified log

  @dashboard
  Scenario: Keep a service-wide chart bucket open to all instances
    Given the dashboard service reports runtime, request and custom metrics
    When I open a gRPC bucket without selecting an instance
    Then the bucket should link to Logs and Traces for all instances
    And the dashboard instance field should be empty

  @dashboard
  Scenario: View the whole retention window
    Given the dashboard service reports runtime, request and custom metrics
    When I open its rolling-range Metrics page
    Then each chart should use at most 60 buckets for the long range

  Scenario Outline: Read a localized Metrics page
    Given runtime metrics have been reported by "web"
    When I open the "<layout>" Metrics with browser languages "<preferences>"
    Then the Metrics "<layout>" should render in "<language>" with matching language metadata

    Examples:
      | layout  | preferences         | language |
      | full    | de-AT, en;q=0.7     | de       |
      | partial | fr, es-MX;q=0.8     | es       |
      | full    | fr-CA               | en       |

  Scenario: Show a localized timeout when a Metrics query expires
    When the Metrics query exceeds the local query deadline
    Then the full Metrics page should show the timeout in Spanish
    And the in-page Metrics query should show the timeout in Spanish
    And the Metrics failure log should identify the timed-out query

  Scenario Outline: Report an unusable Metrics range when opening a link
    When I open a Metrics link from <start> days ago to <end> days ago
    Then the Metrics page should show "<message>" with HTTP <status>

    Examples:
      | start | end | status | message                                                                        |
      | 2     | 3   | 400    | Choose a supported protocol and a valid time range within the configured limit |
      | 10    | 2   | 400    | Choose a supported protocol and a valid time range within the configured limit |
      | 10    | 9   | 410    | This range is outside local retention                                          |

  Scenario Outline: Reject an invalid service entry at startup
    When I start Einblick with service catalog entries '<entries>'
    Then startup should fail with the catalog error '<diagnostic>'

    Examples:
      | entries                                                                                                 | diagnostic              |
      | [{"id":"a","metrics_interval":"1m","transports":[]},{"id":"a","metrics_interval":"1m","transports":[]}] | unique                  |
      | ["a"]                                                                                                   | cannot unmarshal string |
      | [{"id":"a","metrics_interval":"1m"}]                                                                    | Transports              |
      | [{"id":"a","metrics_interval":"1m","transports":["http","http"]}]                                       | unique                  |
      | [{"id":"a","metrics_interval":"1m","transports":["both"]}]                                              | oneof                   |
      | [{"id":"a","transports":[],"metrics_interval":"-1m"}]                                                   | MetricsInterval         |
      | [{"id":"a","transports":[],"metrics_interval":"0s"}]                                                    | MetricsInterval         |
      | [{"id":"a","transports":[]}]                                                                            | MetricsInterval         |
      | [null]                                                                                                  | required                |
