@storage @metrics
Feature: Durable metric ingestion
  Clients receive acknowledgement after their accepted metric points commit.

  Scenario: Einblick retains its own metrics without tracing their delivery
    When Einblick collects a batch of its own metrics
    And a client exports metrics with its active trace context
    Then I can query Einblick's goroutine count
    And trace search should show only the client metric export

  @duckdb
  Scenario Outline: Acknowledge representative metrics without logging their payload
    Given a representative local metric export
    When the client exports metrics using "<compression>" compression
    And the service restarts and reopens the metric storage
    Then the metric export should succeed without partial success
    And the complete supported metric points should be stored once
    And the server should not print telemetry for this export

    Examples:
      | compression |
      | none        |
      | gzip        |

  Scenario: Receive an empty export
    Given an empty metric export
    When the client exports metrics using "gzip" compression
    Then the metric export should succeed without partial success
    And the server should not print telemetry for this export

  Scenario: A valid export succeeds after a malformed request
    Given a malformed metric export
    When the client exports metrics using "none" compression
    And a valid empty export follows
    Then the first export should fail with status "INTERNAL"
    And the metric export should succeed without partial success

  @duckdb
  Scenario: Retain a double gauge, exact unsigned values and a delta sum
    Given a metric export with unsigned times and counts and a delta sum
    When the client exports metrics using "gzip" compression
    And the operator checks the stored metric points
    Then the metric export should succeed without partial success
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Report rejections after supported points commit
    Given an export with valid, invalid and unsupported metric points
    When the client exports metrics using "gzip" compression
    And the operator checks the stored metric points
    Then the response should reject three metric points and explain the causes
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Reject an export without valid collection times
    Given an export with missing metric collection times
    When the client exports metrics using "none" compression
    And the operator checks the stored metric points
    Then the metric export should fail with "INVALID_ARGUMENT"
    And none of the exported metric points should be on disk

  @duckdb
  Scenario: Correct an empty histogram after a partial rejection
    Given a stale histogram marker and a zero-count histogram with a nonzero sum
    When the client exports metrics using "gzip" compression
    And the client corrects the sum and retries only the zero-count histogram
    And the operator checks the stored metric points
    Then the first export should reject one metric point
    And the metric export should succeed without partial success
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Reject a replay that changes only the gauge start and a histogram exemplar
    Given acknowledged metric points
    When the client replays the points with a different gauge start and histogram exemplar
    Then only the two changed metric points should be rejected
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Replay a gauge and retain the original sum and histogram
    Given acknowledged metric points
    When the client replays a gauge and sends changed copies of the sum and histogram
    Then only the two changed metric points should be rejected
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Keep the first reading when one export repeats it across resource groups
    Given a metric export with identical and changed copies of a reading in separate resource groups
    When the client exports metrics using "none" compression
    And the operator checks the stored metric points
    Then only the changed metric point should be rejected
    And the complete supported metric points should be stored once
    And the replayed groups should have no stored resource rows of their own

  @duckdb
  Scenario: Keep one original when two clients submit different readings concurrently
    Given two clients with different readings for the same metric point
    When both clients export their readings concurrently and then retry
    Then only the first committed readings should remain and replay successfully

  @duckdb
  Scenario: Share identical metric headers across restarts and preserve changed metadata
    Given an acknowledged gauge reading
    When after restart the client sends later readings with repeated and revised headers
    Then both exports should be acknowledged
    And the complete supported metric points should be stored once
    And the readings should share two resources, three scopes and four descriptors

  @duckdb
  Scenario: Keep an acknowledged gauge when new readings arrive with copies of it
    Given an acknowledged gauge reading
    When the client exports new readings with identical and changed copies of the gauge
    And the operator checks the stored metric points
    Then only the two changed metric points should be rejected
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Retry an export after a local write failure
    Given a representative local metric export
    When the client exports metrics while local storage cannot commit and retries after repair
    Then the failed metric commit should be retryable without leaving partial data
    And local diagnostics should report a metric export error mentioning "permission denied"
    And the server should not print telemetry for this export
    And the metric export should succeed without partial success
    And the complete supported metric points should be stored once

  @duckdb
  Scenario: Omit the rejected metric name from constraint diagnostics
    Given a representative local metric export
    When the database rejects a repeated metric name from the export
    Then the metric export should fail with "UNAVAILABLE"
    And local diagnostics should report a metric export error mentioning "DuckDB constraint violation"
    And the server should not print telemetry for this export

  @duckdb
  Scenario: Replaying readings under two scope schemas preserves each original point
    Given two identical readings from different instrumentation scope schemas
    When the client exports and replays both readings
    Then both exports should be acknowledged
    And the complete supported metric points should be stored once
