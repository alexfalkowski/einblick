@queries
Feature: Local query configuration
  Scenario Outline: Authenticate each query before validating its parameters
    When a client calls <method> over HTTP without a token
    Then the HTTP query should be rejected as unauthenticated

    Examples:
      | method       |
      | ListLogs     |
      | ListTraces   |
      | GetTrace     |
      | ListMetrics  |
      | QueryMetrics |

  Scenario: Reject a different secret for a registered token ID
    When a client calls ListMetrics over HTTP with the wrong secret
    Then the HTTP query should be rejected as unauthenticated

  Scenario: Reject a previously valid token after revocation
    When a client calls ListMetrics over HTTP after removing its token from the HTTP registry
    Then the HTTP query should be rejected as unauthenticated

  Scenario: Deny a valid token whose subject has no query permission
    When a client calls ListMetrics over HTTP with a valid token for an unlisted subject
    Then the HTTP query should be forbidden

  Scenario: Respect explicit gRPC authentication on the internal listener
    Given an empty log export
    When the client exports logs without a token while gRPC authentication is enabled
    Then the log export should fail with "UNAUTHENTICATED"

  Scenario: Reject startup without HTTP query authentication
    When the server starts without the HTTP token configuration
    Then startup should fail query token validation

  Scenario: Require an explicit query concurrency limit
    When the server starts without query concurrency
    Then startup should fail query concurrency validation

  Scenario Outline: Reject nonpositive query concurrency at startup
    When the server starts with query concurrency set to <limit>
    Then startup should fail query concurrency validation

    Examples:
      | limit |
      | 0     |
      | -1    |
