@backup @backup_restore @duckdb
Feature: Query restored traces
  An investigator can look up traces after startup recovers a missing database.

  Scenario: A restored trace retains both services
    Given an acknowledged trace crosses services and UTC midnight
    And the replacement data volume is empty
    When I look up the trace on a replacement volume after snapshot restore
    Then the lookup should return each resource and scope with its spans in start-time order

  Scenario: Restored data is subject to the current retention cutoff
    Given an acknowledged trace has an expired parent and a future child
    And the replacement data volume is empty
    When I look up the trace on a replacement volume after snapshot restore
    Then only the retained child and its missing-parent marker should be returned
