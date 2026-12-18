@storage @events @duckdb
Feature: Record confirmed deployment events

  Scenario Outline: Acknowledge confirmed events and deduplicate producer retries
    When two producers deliver a "<action>" event with the same ID and one retries
    Then each delivery succeeds and both producer records retain their deployment details

    Examples:
      | action     |
      | deployed   |
      | upgraded   |
      | rolledback |

  Scenario: Reject unsigned, unsupported, inconsistent and conflicting deployments
    When a producer submits unsigned, unsupported, inconsistent, valid and conflicting deliveries
    Then only the valid deployment is recorded

  Scenario: Reject a deployment when storage cannot write it
    When a producer sends a deployment while event storage is unavailable
    Then the service reports a failed delivery and records no deployment

  Scenario: Leave intake disabled when events are not configured
    When a producer sends a deployment to the server with its default configuration
    Then the event intake route is unavailable

  Scenario: Expire deployments by occurrence time without backups
    When the service acknowledges two deployments a week apart and restarts with a shorter retention window
    Then only the recent deployment remains on disk
