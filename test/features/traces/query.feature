@queries @traces
Feature: Query a retained distributed trace
  An investigator can find an exported trace and inspect its retained spans across services.

  Scenario: Look up a trace whose child was acknowledged first
    Given an acknowledged trace crosses services and UTC midnight
    When I look up the retained trace by ID
    Then the lookup should return each resource and scope with its spans in start-time order

  Scenario: Resolve shared sources across exports with reordered attributes
    Given interleaved spans were exported separately from two resources sharing an instrumentation scope
    When I look up the retained trace by ID
    Then the lookup should return each resource and scope with its spans in start-time order

  Scenario: Find a trace with an error on the selected service
    Given an acknowledged trace crosses services and UTC midnight
    When I filter traces by one service, operation, duration and error status
    Then only a span matching every trace filter should produce a result
    And a minimum duration one nanosecond longer should exclude the matching span

  Scenario: Page through distinct traces
    Given two acknowledged traces have multiple spans matching the operation
    When I page through traces with the matching operation
    And I narrow the operation search to error spans
    Then each trace should appear once with its latest matching span
    And only the earlier error span from each trace should match the narrowed search

  Scenario: Select the exact reported span status
    Given two acknowledged traces have multiple spans matching the operation
    When I search the operation for each OTLP span status
    Then each result should identify a span with the requested status

  Scenario: Validate trace status and duration limits
    Given an acknowledged trace crosses services and UTC midnight
    When I search with unknown status and boundary durations
    Then unsupported filters should be rejected and the largest duration accepted

  Scenario: Search for a span longer than a signed nanosecond count
    Given an acknowledged span lasts more than the signed nanosecond range
    When I search with its exact duration as the minimum
    Then the trace summary should return its exact duration

  Scenario: Look up an unknown trace ID
    When I look up a trace ID with no retained spans
    Then the lookup should return no spans

  Scenario: An ID-only lookup includes future spans and excludes expired parents
    Given an acknowledged trace has an expired parent and a future child
    When I look up the retained trace by ID
    Then only the retained child and its missing-parent marker should be returned

  Scenario: Read every retained span when a trace exceeds the search page limit
    Given an acknowledged trace exceeds the configured search page limit
    When I look up the retained trace over HTTP
    Then the lookup should return each resource and scope with its spans in start-time order

  Scenario: A timed-out lookup returns no partial results
    Given an acknowledged trace crosses services and UTC midnight
    When I look up the trace with an expired query budget
    Then the trace lookup should time out without returning any spans
    And local diagnostics should report "trace query failed" with "context deadline exceeded"
