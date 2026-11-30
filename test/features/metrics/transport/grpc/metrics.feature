@receipt
Feature: Development metric receipt
  Local clients receive a receipt response. The server discards the metrics payload.

  Scenario Outline: Acknowledge representative metrics without logging their payload
    Given a representative local metric export
    When the client exports metrics using "<compression>" compression
    Then the metric export should succeed without partial success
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
