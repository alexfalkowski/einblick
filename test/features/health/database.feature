@duckdb
Feature: Required local database
  The service requires a usable file-backed local database.

  Scenario: Reject a database path that names a directory
    When the server starts with an unusable database file
    Then startup should fail because the database file cannot be opened

  Scenario Outline: Reject a database path that would use in-memory storage
    When the server starts with configuration "<config>"
    Then startup should fail database path validation with "<rule>"

    Examples:
      | config                   | rule     |
      | empty_database_path.yaml | required |
      | memory_database.yaml     | ne       |

  Scenario Outline: Reject a nonpositive expiration batch size at startup
    When the server starts with an expiration batch size of <size>
    Then startup should fail expiration batch size validation

    Examples:
      | size |
      | 0    |
      | -1   |

  @storage
  Scenario: Local cleanup preserves committed batches and continues after one signal fails
    Given expired logs, spans, metric points and deployments
    And expiration is limited to 1 record per transaction
    When local expiration runs without backups and the last metric resource cannot be removed
    Then the failed batch should leave 1 metric point for a later pass
    And cleanup should report 3 expired metric points
    And cleanup should report 2 expired logs, 2 expired spans and 2 expired events
