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

  Scenario: Browse deployments without enabling intake
    When I open Events and submit a deployment without webhook signing configured
    Then deployment history should be available and no deployment should be recorded

  Scenario: Expire deployments by occurrence time without backups
    When the service acknowledges two deployments a week apart and restarts with a shorter retention window
    Then only the recent deployment remains on disk
