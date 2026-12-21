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

  Scenario: Expiration keeps shared headers for a later collection
    Given acknowledged metric points outside retention
    When the client exports current readings with the same headers and a snapshot is verified
    Then both exports should be acknowledged
    And the complete supported metric points should be stored once
    And only one copy of the metric headers should remain

  Scenario: An expired metric export acknowledged during upload survives verification
    Given acknowledged metric points outside retention
    When another expired metric export is acknowledged during snapshot upload and verification resumes
    Then only the late metric export should remain on the live volume
