@backup @duckdb
Feature: Restore and expire committed metrics

  @backup_restore
  Scenario: Replaying an export after restore keeps the original metric points
    Given acknowledged metric points and an empty replacement volume
    When the client replays the same export after snapshot restore
    Then the metric export should succeed without partial success
    And the complete supported metric points should be stored once
    And the restored series should show twelve goroutines

  Scenario: A verified snapshot permits expired metric points to be reclaimed
    Given acknowledged metric points outside retention
    When a verified snapshot covers those metrics and the client exports them again
    Then the expired metric points should have been reclaimed before the retry
    And the metric export should succeed without partial success
    And the complete supported metric points should be stored once

  Scenario: An expired metric export acknowledged during upload survives verification
    Given acknowledged metric points outside retention
    And expiration is limited to 3 records per transaction
    When another expired metric export is acknowledged during snapshot upload and verification resumes
    Then only the late metric export should remain on the live volume
    And cleanup should report 4 expired metric points

  Scenario: A failed cleanup batch preserves earlier commits and the verified backup
    Given acknowledged metric points outside retention
    And expiration is limited to 2 records per transaction
    When the database rejects removal of the last metric resource after verification
    Then the failed batch should leave 2 metric points for a later pass
    And cleanup should report 2 expired metric points

  Scenario: Cleanup commits 25000 points at a time by default
    Given an acknowledged export of 25001 expired gauge readings
    When the database rejects removal of the last metric resource after verification
    Then the failed batch should leave 1 metric point for a later pass
    And cleanup should report 25000 expired metric points

  Scenario: Failure rolls back all 25000 points when the export fits one default batch
    Given an acknowledged export of 25000 expired gauge readings
    When the database rejects removal of the last metric resource after verification
    Then the failed batch should leave 25000 metric points for a later pass
