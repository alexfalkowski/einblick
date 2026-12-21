@storage @traces
Feature: Durable trace ingestion
  Local clients receive acknowledgement after their accepted spans commit.

  @duckdb
  Scenario Outline: Acknowledge representative traces without logging their payload
    Given a representative local trace export
    When the client exports traces using "<compression>" compression
    And the service restarts and reopens the trace storage
    Then the trace export should succeed without partial success
    And the complete trace should be stored once
    And the server should not print telemetry for this export

    Examples:
      | compression |
      | none        |
      | gzip        |

  @duckdb
  Scenario: Trace a client export and retain Einblick's own spans without a loop
    Given a client trace has been exported with its active trace context
    When a browser request continues that trace in Einblick
    Then lookup should show the original spans and Einblick's export and browser spans
    And trace search should show only the client export

  Scenario: Receive an empty export
    Given an empty trace export
    When the client exports traces using "gzip" compression
    Then the trace export should succeed without partial success
    And the server should not print telemetry for this export

  Scenario: A valid export succeeds after a malformed request
    Given a malformed trace export
    When the client exports traces using "none" compression
    And a valid empty export follows
    Then the first export should fail with status "INTERNAL"
    And the trace export should succeed without partial success

  @duckdb
  Scenario: Replaying a child leaves the original and a later parent on disk
    Given a representative local trace export
    When the child is exported twice before a batch containing its changed copy and the parent
    And the operator checks the stored trace
    Then the child exports should succeed and only the changed copy should be rejected
    And the complete trace should be stored once

  @duckdb
  Scenario: Replays distinguish an explicitly empty status from an absent status
    Given a trace with an empty parent status and no child status
    When the client exports traces using "none" compression
    Then the trace export should succeed without partial success
    When the client replays both spans unchanged
    Then the trace export should succeed without partial success
    When the client swaps the two statuses and sends the changed spans alone and with the originals
    Then only the two copies with changed status presence should be rejected
    When the operator checks the stored trace
    Then the complete trace should be stored once

  @duckdb
  Scenario: An export of invalid spans is rejected
    Given a trace export with invalid spans
    When the client exports traces using "none" compression
    And the operator checks the stored trace
    Then the trace export should fail with "INVALID_ARGUMENT"
    And the trace rejection should explain the invalid IDs and timestamps
    And none of the exported spans should be on disk

  @duckdb
  Scenario Outline: A client can correct a rejected parent span ID
    Given a representative local trace export
    When the client sends a span with a <length>-byte parent ID alone and then with its valid child
    And the client retries the rejected span with its parent ID cleared
    And the operator checks the stored trace
    Then the malformed-only export should fail with an invalid parent ID diagnostic
    And the mixed export should reject only the malformed span
    And the trace export should succeed without partial success
    And the complete trace should be stored once

    Examples:
      | length |
      | 1      |
      | 9      |

  @duckdb
  Scenario: A failed local commit is retryable
    Given a representative local trace export
    When the client exports traces while the database cannot commit
    And the operator checks the stored trace
    Then the trace export should fail with "UNAVAILABLE"
    And local diagnostics should report a trace export error mentioning "permission denied"
    And the server should not print telemetry for this export
    And none of the exported spans should be on disk

  @duckdb
  Scenario: Omit the rejected operation name from constraint diagnostics
    Given a representative local trace export
    When the database rejects a repeated span name from the export
    Then the trace export should fail with "UNAVAILABLE"
    And local diagnostics should report a trace export error mentioning "DuckDB constraint violation"
    And the server should not print telemetry for this export

  @duckdb
  Scenario: Replay compares each span with its original resource and scope
    Given acknowledged spans that share their resource and scope
    When the client replays them with a mixture of original and changed headers
    And the operator checks the stored trace
    Then only the spans with changed headers should be rejected
    And the complete trace should be stored once

  @duckdb
  Scenario: The first valid copy of a new span wins within an export
    Given a representative local trace export
    When one export contains invalid, valid and identical spans plus copies with changed times, events, resources or scopes
    And the operator checks the stored trace
    Then only the invalid and conflicting copies should be rejected
    And the complete trace should be stored once

  @duckdb
  Scenario: Share trace headers across exports of different spans
    Given new spans that share their resource and scope
    When the client exports each span separately
    And the operator checks the stored trace
    Then the complete trace should be stored once
    And the four spans should reference two resources and two scopes

  @duckdb
  Scenario: Compare shared headers across new spans in one export
    Given new spans that share their resource and scope
    When the client sends them and their copies with mixed headers in one export
    And the operator checks the stored trace
    Then only the spans with changed headers should be rejected
    And the complete trace should be stored once
