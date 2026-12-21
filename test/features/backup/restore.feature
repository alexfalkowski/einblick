@backup @backup_restore @duckdb
Feature: Recover a missing database at startup
  Scenario: A replacement volume starts with the latest completed snapshot
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator starts from R2 with older completed and newer unfinished snapshots present
    Then the restored service serves the acknowledged logs
    And the recovered DuckDB file contains the original rows and has no staged restore file
    And the intact database still serves those logs when R2 is unavailable on restart
    And the restart omits the R2 absence notice
    And the recovered service accepts another log export

  Scenario: Startup restores a Snappy snapshot after the compression setting changes
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator publishes with "snappy" and restores with the default compression
    Then the published snapshot has the ".duckdb.snappy" suffix
    And the published snapshot has the "sNaPpY" stream identifier
    And the restored service serves the acknowledged logs
    And the recovered DuckDB file contains the original rows and has no staged restore file

  Scenario: Restored spans retain their content and replay identity
    Given the service has acknowledged a trace export for backup
    And the replacement data volume is empty
    When the operator restores the latest snapshot and the client replays the trace
    Then the trace export should succeed without partial success
    And the complete trace should be stored once
    And the covered trace should have expired from the original volume

  Scenario: Restored events retain their payloads and replay identity
    Given the service has acknowledged a deployment and a job event for backup
    And the replacement data volume is empty
    When the operator restores the latest snapshot and the producer replays both events
    Then both replays succeed and each original event is stored once

  Scenario: A snapshot from the log-only schema restores after upgrade
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator restores a snapshot from before trace persistence
    Then the restored service serves the acknowledged logs
    And the recovered DuckDB file contains the original rows and has no staged restore file

  Scenario: An empty backup prefix allows first boot
    Given the replacement data volume is empty
    When the operator starts with an unused backup prefix
    Then the service is ready with an empty database
    And startup reports that R2 has no completed snapshot

  Scenario: A prefix with only retired snapshot formats allows first boot
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator starts with only marked .duckdb and .duckdb.zst snapshots
    Then startup reports that R2 has no completed snapshot
    And the service publishes a new Zstandard backup from an empty database

  Scenario: A replacement volume can recover a completed snapshot ahead of its clock
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator starts with the only completed snapshot dated ahead of the replacement host's clock
    Then the restored service serves the acknowledged logs
    And the recovered DuckDB file contains the original rows and has no staged restore file

  Scenario: A dangling database symlink keeps the service unready
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator starts with a database symlink whose target is missing
    Then startup fails without installing a database and reports "database path is a dangling symlink"
    And the database symlink still points to its missing target

  Scenario: A database symlink to an intact file can reopen during an R2 outage
    Given the service has acknowledged a log export for backup
    And the replacement data volume is empty
    When the operator restarts with an intact database behind a symlink while R2 is unavailable
    Then the intact database still serves those logs when R2 is unavailable on restart

  Scenario: An interrupted download can be retried on the same volume
    Given the service has acknowledged logs in a database large enough for multipart backup
    And the replacement data volume is empty
    When the operator restarts after a restore is interrupted during download
    Then there was no live database or readiness during the interrupted download
    And the restored service serves the acknowledged logs
    And the recovered DuckDB file contains the original rows and has no staged restore file

  Scenario Outline: Failed recovery keeps the service unready
    Given the replacement data volume is empty
    When the operator starts recovery and <failure>
    Then startup fails without installing a database and reports "<diagnostic>"

    Examples:
      | failure                                | diagnostic                                             |
      | R2 is unavailable                      | (503)                                                  |
      | the restore deadline expires           | context deadline exceeded                              |
      | the download is damaged                | remote object checksum verification failed             |
      | the compressed snapshot is invalid     | decompress snapshot                                    |
      | the marker disagrees with the database | object checksum differs from expected                  |
      | the snapshot changes before download   | remote object changed during verification              |
      | the snapshot uses a newer schema       | unsupported storage schema version 5                   |
      | the snapshot omits a prior migration   | missing (out-of-order) migration                       |
      | the snapshot is missing a log column   | snapshot is missing required storage tables or columns |
      | log payloads use the old JSON type     | snapshot is missing required storage tables or columns |
      | a log resource ID has no default       | snapshot is missing required log ID defaults           |
      | a log scope ID has no default          | snapshot is missing required log ID defaults           |
      | a log record ID has no default         | snapshot is missing required log ID defaults           |
      | the snapshot lacks a trace column      | snapshot is missing required storage tables or columns |
      | metric payloads use the old JSON type  | snapshot is missing required storage tables or columns |
      | the snapshot lacks a metric column     | snapshot is missing required storage tables or columns |
      | the snapshot lacks an event column     | snapshot is missing required storage tables or columns |
      | the snapshot contains a log view       | snapshot is missing required storage tables or columns |
      | the migration history is a view        | snapshot is missing required storage tables or columns |
