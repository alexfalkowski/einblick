@site @metrics
Feature: Open the Metrics page for a configured service

  Scenario: Show the panels for each configured service
    When I open Metrics for the configured services
    Then each service should show the configured server panels and runtime context
    And the service picker should follow configuration order and select the first service by default

  Scenario: Open a gRPC investigation for an HTTP-only service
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

  Scenario: Read traffic and latency across instances
    Given an uncatalogued service reports runtime, request and custom metrics
    And it reports a measured zero followed by a stale goroutine sample
    When I open its fixed-range Metrics page
    Then Metrics should show pooled latency, traffic and non-success rates in their display units
    And the goroutine chart should show zero and stale as distinct states

  Scenario: Narrow the dashboard through a catalog resource selector
    Given an uncatalogued service reports runtime, request and custom metrics
    When I open its Metrics page with catalog resource attribute service.instance.id set to "worker-a"
    Then Metrics should show the rates for only the selected resource

  Scenario: Distinguish allocation readings from buckets without a usable rate
    Given an uncatalogued service reports runtime, request and custom metrics
    When I open its fixed-range Metrics page
    Then the runtime charts should show instance readings only when inspecting a bucket

  Scenario: Read small allocation changes for a runtime instance without JavaScript
    Given a service reports large allocation counts as integers and doubles
    When I open its fixed-range Metrics page
    Then the allocation chart should show the small increases and the measured zero
    And the shortened legend label should reveal the full instance ID "worker-allocations-0001"

  Scenario: Compare writable space across instances and mounts
    Given a worker reports filesystem capacity and usage
    When I open its fixed-range Metrics page
    Then Filesystem should identify the mounts and show these bucket readings
      | chart           | worker-a /data | worker-a /work | worker-b /data |
      | Utilization     | 75 %           | 20 %           | 75 %           |
      | Available space | 5 GiB          | 8 GiB          | 10 GiB         |
      | Used space      | 15 GiB         | 2 GiB          | 30 GiB         |
      | Total capacity  | 22 GiB         | 12 GiB         | 42 GiB         |
    And a used-space sample without available space should leave utilization unavailable

  Scenario: Narrow filesystem charts to one instance
    Given a worker reports filesystem capacity and usage
    When I open Metrics for filesystem instance "worker-b"
    Then Filesystem should show only the mounts for "worker-b"

  Scenario Outline: Select a reporting instance by name from the Filesystem legend
    Given workers report filesystem metrics with pod and host names
    When I select "worker-pod" from the Filesystem legend on a <range>-range Metrics page
    Then the legend should identify "worker-host" as "worker-a" and "worker-pod" as "worker-b"
    And Metrics should show only "worker-b" for the selected protocol and interval

    Examples:
      | range   |
      | fixed   |
      | rolling |

  Scenario: Keep chartable mounts visible within a one-result limit
    Given the first instance reports only reserved space and overflow, and another reports mount capacity and usage
    When I open Metrics with a result limit of 1
    Then Filesystem should show "/data · worker-b" with "42 GiB" total capacity

  Scenario: Limit the displayed mounts for one instance
    Given a worker reports filesystem capacity and usage
    When I open Metrics for filesystem instance "worker-a" with a result limit of 1
    Then Filesystem should show "/data · worker-a" with "22 GiB" total capacity
    And Filesystem should report omitted mounts

  Scenario: Compare reporting instances when some mounts exceed the result limit
    Given a worker reports filesystem capacity and usage
    When I open Metrics with a result limit of 2
    Then Filesystem should identify the mounts and show these bucket readings
      | chart           | worker-a /data | worker-b /data |
      | Utilization     | 75 %           | 75 %           |
      | Available space | 5 GiB          | 10 GiB         |
      | Used space      | 15 GiB         | 30 GiB         |
      | Total capacity  | 22 GiB         | 42 GiB         |
    And Filesystem should report omitted mounts

  Scenario: Compare SQL and Redis operation latency, error rates and connection counts
    Given a service reports SQL and Redis client metrics
    When I open its fixed-range Metrics page
    Then the client panels should show these readings
      | client | p50 ms | p95 ms | p99 ms | ops/s | errors/s | connections |
      | SQL    | 7.5    | 9.75   | 9.95   | 4     | 1        | 3           |
      | Redis  | 15     | 19.5   | 19.9   | 5     | 1        | 7           |

  Scenario: Read fast requests while another instance reports no new requests
    Given a busy and an idle instance report request durations using different histogram boundaries
    When I open its fixed-range Metrics page
    Then HTTP and gRPC should show latency estimates within the first 5 ms bucket

  Scenario: Compare outbound calls for a worker without a server panel
    Given a worker reports outbound HTTP and gRPC metrics
    When I open HTTP-filtered Metrics for worker instance "worker-a"
    Then Outbound should show four charts for each client with these readings
      | client      | unit    | traffic   | latency    | errors                     | spread |
      | HTTP client | req/s   | 6 req/s   | p99 198 ms | 3 req/s · Partial coverage | 1.98×  |
      | gRPC client | calls/s | 3 calls/s | p99 198 ms | 1 calls/s                  | 1.98×  |

  Scenario: SQL operation totals include observations with unknown outcomes
    Given a service reports SQL operations with overflowed attributes
    When I open its fixed-range Metrics page
    Then SQL traffic and latency should include overflow while error coverage distinguishes unknown and partial outcomes

  Scenario: Inspect an exact time bucket for one runtime instance
    Given an uncatalogued service reports runtime, request and custom metrics
    When I open an observed runtime bucket for instance "worker-a"
    Then the selected interval and instance should carry through to its readings

  Scenario Outline: Investigate a gRPC chart bucket across signals
    Given a service reports correlated telemetry and requests from other sources
    When I investigate a gRPC chart bucket for the instance selected by the <source>
    Then the linked views should keep the service, protocol, instance and exact bucket
    And the waterfall should include the downstream span
    And all protocols should include the instance's unclassified log

    Examples:
      | source          |
      | instance field  |
      | service catalog |

  Scenario: View the whole retention window
    Given an uncatalogued service reports runtime, request and custom metrics
    When I open its rolling-range Metrics page
    Then each chart should use at most 60 buckets for the long range

  Scenario Outline: Read a localized Metrics page
    When I open the "<layout>" Metrics with browser languages "<preferences>"
    Then the Metrics "<layout>" should render in "<language>" with matching language metadata

    Examples:
      | layout  | preferences         | language |
      | full    | de-AT, en;q=0.7     | de       |
      | partial | fr, es-MX;q=0.8     | es       |
      | full    | fr-CA               | en       |
      | partial | invalid;q=no, x-??? | en       |

  Scenario: Report a localized timeout when refreshing Metrics
    When the Metrics refresh exceeds the local query deadline
    Then the refresh should report the timeout in Spanish

  Scenario Outline: Reject an invalid service entry at startup
    When I start Einblick with service catalog entries '<entries>'
    Then startup should fail with the catalog error '<diagnostic>'

    Examples:
      | entries                                                                 | diagnostic               |
      | [{"id":"a","transports":[]},{"id":"a","transports":[]}]                 | unique                   |
      | ["a"]                                                                   | cannot unmarshal string  |
      | [{"id":"a"}]                                                            | Transports               |
      | [{"id":"a","transports":["http","http"]}]                               | unique                   |
      | [{"id":"a","transports":["both"]}]                                      | oneof                    |
      | [{"id":"a","transports":[],"resource_attributes":{"service.name":"b"}}] | conflicts with           |
      | [{"id":"a","transports":[],"resource_attributes":{"":"production"}}]    | empty resource attribute |
      | [null]                                                                  | required                 |
      | [{"id":"a","transports":[],"resource_attributes":{"region":24}}]        | cannot unmarshal number  |
