@receipt
Feature: Development trace receipt
  Local clients receive a receipt response. The server discards the traces payload.

  Scenario Outline: Acknowledge representative traces without logging their payload
    Given a representative local trace export
    When the client exports traces using "<compression>" compression
    Then the trace export should succeed without partial success
    And the server should not print telemetry for this export

    Examples:
      | compression |
      | none        |
      | gzip        |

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
