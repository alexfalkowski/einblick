@queries @metrics
Feature: Discover and query committed metric series

  Background:
    Given an uncatalogued service reports runtime, request and custom metrics

  Scenario: Discover native instruments across pages
    When I discover instruments across pages
    Then discovery should list the original instruments once
    And discovery should reject a damaged token and a token used with changed filters

  Scenario: Query a custom gauge by instance and across workers
    When I query queue depth by instance and across workers
    Then the two queue series should carry their original instance and labels
    And the queue response should distinguish an exact integer, zero, a stale marker and a gap
    And the combined queue series should report the observed total and partial coverage

  Scenario: Allocation rates use lookback, handle resets and skip ambiguous intervals
    When I query the cumulative and delta allocation rates
    Then the allocation series should show the exact rates and gaps
    And the allocation interval ending at the same time as another should have unavailable coverage

  Scenario Outline: A gap between reported intervals leaves a partially observed minute
    Given the reported <temporality> job durations have a gap within the first minute
    When I query the job rate and duration percentiles over three minutes
    Then the job rates should distinguish the partial minute, the observed minute and the empty minute
    And the duration percentiles should reflect only the recorded jobs

    Examples:
      | temporality |
      | delta       |
      | cumulative  |

  Scenario Outline: Read one hour of job rates by UTC minute
    Given the reported delta job durations have a gap within the first minute
    When I query an hour of job rates ending <offset> seconds past the minute
    Then the job series should have <count> buckets with <edge> seconds at each end

    Examples:
      | offset | count | edge |
      | 0      | 60    | 60   |
      | 30     | 61    | 30   |

  Scenario: A cumulative rate uses only predecessors inside local retention
    Given cumulative counter samples on both sides of the retention cutoff
    When I query the rate across the cutoff and again after the first retained sample
    Then the clipped range should show an unavailable rate followed by an observed rate
    And the later range should use the retained predecessor to show the same rate

  Scenario: Request series preserve status dimensions and compatible distributions
    When I query request rates and duration percentiles
    Then the HTTP request rates should retain their status labels
    And the cumulative gRPC request counts should yield four calls per second across both instances
    And both duration series should report percentiles in seconds and mark incompatible buckets unavailable

  Scenario: The series API leaves percentiles in an open-ended bucket unavailable
    Given a busy and an idle instance report request durations using different histogram boundaries
    When I query request rates and duration percentiles
    Then the API should return the observed rate and leave the first-bucket percentiles unavailable

  Scenario: Incompatible calculations and expired ranges fail explicitly
    When I request unsupported calculations and an expired metric range
    Then the API should reject the invalid calculations and report the expired range

  Scenario: Metric API deadlines are visible in local diagnostics
    When I discover and query metrics with an expired query budget
    Then both metric API requests should time out
    And local diagnostics should report "metric discovery failed" with "context deadline exceeded"
    And local diagnostics should report "metric query failed" with "context deadline exceeded"

  Scenario: A counter keeps small increases across numeric representations
    Given a cumulative counter alternates between double and integer readings above double precision
    When I query the rate of the mixed counter
    Then both one-count increases should contribute to the rate

  Scenario: A delta distribution remains usable without an interval duration
    Given one worker reports a wide histogram without a start time and another reports zero observations
    When I query the worker percentiles, their combined percentiles and the busy worker rate
    Then the worker and combined median should agree inside the finite bucket
