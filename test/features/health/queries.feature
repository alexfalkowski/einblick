@queries
Feature: Local query configuration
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
