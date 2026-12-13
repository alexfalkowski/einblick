@backup @duckdb
Feature: Daily database backups
  Scenario: A verified backup is visible in Einblick and in the pod logs
    Given the service has acknowledged a log export for backup
    When ordinary and self-exported log batches commit before the backup is verified
    Then the operator can find the backup verification in both log destinations
    And only the ordinary log batch has a searchable commit
    And failed log queries are searchable in Einblick

  Scenario: Follow DuckDB snapshot work in one waterfall
    Given the service has acknowledged a log export for backup
    When the operator opens the trace for a verified backup
    Then the backup waterfall shows the DuckDB copy and commit under the backup span

  Scenario: A log write failure is searchable while a failed self-export stays in the pod logs
    Given the service has acknowledged a log export for backup
    When ordinary and self-exported log batches encounter a write conflict
    Then only the ordinary export failure is searchable in Einblick

  Scenario: A restart reuses a verified backup with group-accessible staging
    Given the service has acknowledged a log export for backup
    When the service publishes a backup and restarts with group-accessible staging
    Then the verified backup contains the acknowledged logs
    And the verified backup is stored as a Zstandard file
    And the restart reuses the completed backup
    And the backup workspace is clear

  Scenario: An interrupted upload can be verified without recapturing later logs
    Given the service has acknowledged a log export for backup
    When the service restarts after an interrupted snapshot upload
    Then the object uploaded before the interruption had no verification marker
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario: An overdue staged backup is retried before a fresh capture
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When R2 recovers while an overdue staged backup is waiting to retry
    Then the staged backup is verified on its own without another restart
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario Outline: A staged backup captured ahead of the clock leaves the current backup due
    Given the service has acknowledged a log export for backup
    And the backup retry delay is <retry>s
    When the service restarts with a staged backup captured <seconds> seconds ahead of its clock
    Then the staged backup is verified on its own without another restart
    And the service discovered the backup ahead of its clock and reported its capture time
    And the next backup is dated within the current service run
    And the next backup is dated <order> the staged backup
    And the verified backup contains the acknowledged logs

    Examples:
      | seconds | retry | order  |
      | 23      | 24    | after  |
      | 172800  | 1     | before |

  @backup_staging
  Scenario: A failed R2 listing leaves the last verified staged backup visible
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When R2 listing fails on the pass after a future-dated staged backup verifies
    Then the service discovered the backup ahead of its clock and reported its capture time
    And the failure reports that backup's capture time and age

  @backup_staging
  Scenario Outline: A failed fresh capture reports the verified backup ahead of the clock
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When staging changes before the follow-up capture with the remote backup "<state>"
    Then the staged backup is verified on its own without another restart
    And the failure reports that backup's capture time and age

    Examples:
      | state                  |
      | intact                 |
      | temporarily unreadable |

  @backup_staging
  Scenario Outline: A failed fresh capture omits a recovery point confirmed to be unavailable
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When staging changes before the follow-up capture with the remote backup "<state>"
    Then the staged backup is verified on its own without another restart
    And the failure omits the last verified capture time and age

    Examples:
      | state              |
      | missing its file   |
      | incorrectly marked |

  @backup_staging
  Scenario: An unreadable future marker does not block an overdue capture
    Given the service has acknowledged a log export for backup
    And the R2 circuit breaker opens after one failure
    And the backup retry delay is 1s
    When the future backup's marker becomes unreadable while the previous backup is overdue
    Then the service discovered the backup ahead of its clock and reported its capture time
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario Outline: A retry reports the older verified backup after the clock catches up
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When the future backup is "<state>" after the clock catches up and the retry fails during "<operation>"
    Then the failure reports that backup's capture time and age
    And the next failure after the clock catches up reports the older verified backup

    Examples:
      | state              | operation           |
      | missing its file   | upload              |
      | incorrectly marked | upload              |
      | missing its file   | another marker read |

  @backup_staging
  Scenario: A fresh upload retry reports its own capture while the future marker is unreadable
    Given the service has acknowledged a log export for backup
    And the backup retry delay is 1s
    When the fresh upload succeeds on retry while the future backup's marker is unreadable
    Then the failure reports that backup's capture time and age
    And the verified backup contains the acknowledged logs
    And the verification log reports the retried upload's capture time

  Scenario: A late expired export stays until its own backup is verified
    Given acknowledged logs outside the configured local retention window
    When another expired export arrives during an interrupted backup and verification fails before succeeding on retry
    Then both exports remain on disk after the failed verification
    And the verified backup covers the first export
    And the late export remains on disk until the next verified backup

  Scenario: An expired trace acknowledged during upload survives backup verification
    Given the service has acknowledged a trace export for backup
    When a second expired trace arrives during upload and the interrupted backup is verified
    Then only the late trace should remain on the live volume

  @backup_verification
  Scenario: A marked backup must pass read-back verification before logs expire after a compression change
    Given acknowledged logs outside the configured local retention window
    When the service retries a marked backup whose read-back fails and then succeeds after switching to "s2"
    Then both exports and the staged copy remain after the marked backup fails verification
    And only the covered export expires after the marked backup verifies

  @backup_staging
  Scenario: An unreadable staged copy does not stop later backups
    Given acknowledged logs outside the configured local retention window
    When a committed upload is verified after its staged copy becomes unreadable
    Then the worker skips expiration, clears staging, and keeps both exports
    And the next verified backup covers both exports so they can expire

  Scenario: A database reset starts a new backup history after an interrupted upload
    Given the service has acknowledged a log export for backup
    When the operator resets the database and backup prefix after an interrupted upload
    Then the new backup prefix contains a verified copy of the empty database

  @backup_staging
  Scenario: A damaged staged backup is replaced after restart
    Given the service has acknowledged a log export for backup
    When a staged snapshot is damaged after a failed upload and the service restarts
    Then the verified backup has a new identity
    And the verified backup contains the acknowledged logs

  @backup_verification
  Scenario: Repeated verification download errors leave the snapshot eligible for retry
    Given the service has acknowledged a log export for backup
    When the verification download is damaged and the service retries after restart
    Then the object uploaded before the interruption had no verification marker
    And a staged copy was kept for the retry
    And the verified backup contains the acknowledged logs

  @backup_verification
  Scenario: A damaged marker download leaves the staged snapshot eligible for retry
    Given the service has acknowledged a log export for backup
    When a marker download is damaged during staged retry and the service restarts again
    Then a staged copy was kept for the retry
    And retry verified the original uploaded object
    And the verified backup contains the acknowledged logs

  Scenario: A marker without its database does not defer a replacement backup
    Given the service has acknowledged a log export for backup
    When the database object expires before its marker and the service restarts
    Then the verified backup replaces the missing database object with a new capture
    And the verified backup contains the acknowledged logs

  Scenario: A multipart backup is verified after its completion acknowledgement is lost
    Given the service has acknowledged logs in a database large enough for multipart backup
    When the service restarts after an interrupted snapshot upload
    Then the interrupted upload had committed a multipart snapshot
    And the object uploaded before the interruption had no verification marker
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario: Unusable backup staging leaves local ingestion available
    Given the service has acknowledged a log export for backup
    When the client exports logs after a restart with unusable backup staging
    Then the log export should succeed without partial success
    And the backup worker reports the staging failure
    And the backup prefix is empty

  @backup_staging
  Scenario: Replacing staging requires a service restart
    Given the service has acknowledged a log export for backup
    When the staging directory is replaced before capture
    Then the replacement staging directory and backup prefix stay empty

  @backup_staging
  Scenario: An abandoned working copy does not prevent capture
    Given the service has acknowledged a log export for backup
    When the service encounters an abandoned capture while running
    Then the verified backup contains the acknowledged logs
    And the backup workspace is clear

  @backup_staging
  Scenario: An intact upload can be verified when its staged copy is damaged
    Given the service has acknowledged a log export for backup
    When the service resumes a committed upload with damaged staging and discovery is unavailable
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And the backup failure reports the age of the verified copy
    And the operator is told expiration was skipped because the staged checksum differs

  Scenario: A cleanup failure leaves the verified recovery point visible
    Given the service has acknowledged a log export for backup
    When the staging directory is replaced during backup verification
    Then the verified backup contains the acknowledged logs
    And the backup failure reports the age of the verified copy

  Scenario: A future-dated backup does not prevent the next capture
    Given the service has acknowledged a log export for backup
    When a future-dated pair is present in the R2 prefix
    Then the verified backup contains the acknowledged logs

  @backup_staging
  Scenario: Graceful shutdown aborts an active multipart upload and restart retries it
    Given the service has acknowledged logs in a database large enough for multipart backup
    When the service stops while uploading a part and then restarts
    Then the unfinished upload was aborted before a marker could appear
    And a staged copy was kept for the retry
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario: A temporary R2 failure does not leave an interrupted multipart upload behind
    Given the service has acknowledged logs in a database large enough for multipart backup
    When the service restarts after R2 temporarily rejects canceling an interrupted upload
    Then the unfinished upload was aborted before a marker could appear
    And the verified backup contains the acknowledged logs

  @backup_staging
  Scenario: A newer committed upload can be recovered after staging is lost
    Given the service has acknowledged a log export for backup
    When the staged database is lost and an older backup marker is unreadable on restart
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object

  Scenario: A corrupt committed upload does not block the next backup
    Given the service has acknowledged a log export for backup
    When the committed snapshot is corrupt and the service restarts after losing staging
    Then the corrupt upload remains unmarked at its original key
    And the verified backup contains the acknowledged logs

  @backup_verification
  Scenario: An older intact upload is recoverable when the newest cannot be read
    Given the service has acknowledged a log export for backup
    When staging is lost and the newest committed upload is unreadable on restart
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And the backup failure reports the age of the verified copy

  Scenario Outline: A corrupt verification marker does not block the next backup
    Given the service has acknowledged a log export for backup
    When the service restarts with a corrupt verification marker and <staging> staging
    Then the corrupt marker and its database remain at their original keys
    And the verified backup contains the acknowledged logs

    Examples:
      | staging  |
      | retained |
      | lost     |

  @backup_verification
  Scenario Outline: A database object expires during verification
    Given the service has acknowledged a log export for backup
    When staging is lost and the committed upload expires while verifying the "<object>"
    Then the verified backup contains the acknowledged logs
    And the verified backup replaces the missing database object with a new capture

    Examples:
      | object          |
      | database        |
      | existing marker |
      | new marker      |

  @backup_verification
  Scenario Outline: A database replaced during verification does not defer a new backup
    Given the service has acknowledged a log export for backup
    When staging is lost and the committed upload is replaced while verifying the "<object>"
    Then the replacement object stays at the original key
    And the verified backup contains the acknowledged logs

    Examples:
      | object          |
      | database        |
      | existing marker |
      | new marker      |

  @backup_staging
  Scenario: A committed upload can be verified while staging is unavailable
    Given the service has acknowledged a log export for backup
    When the next backup check finds a committed upload with staging unavailable
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And the replacement staging directory stays empty
    And the backup failure reports the age of the verified copy

  @backup_staging
  Scenario: A staging cleanup failure leaves a newer upload recoverable
    Given the service has acknowledged a log export for backup
    When the worker cannot clean up an older staged backup during retry
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And the replacement staging directory stays empty
    And the backup failure reports the age of the verified copy

  @backup_verification
  Scenario: A newer upload is recoverable when an older staged retry trips its circuit breaker
    Given the service has acknowledged a log export for backup
    When an older staged backup's marker is unreadable on restart with the circuit breaker enabled
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And a staged copy was kept for the retry
    And the retry failure reports the newer verified capture

  @backup_staging
  Scenario: A committed upload is recoverable after a transient staged retry failure
    Given the service has acknowledged a log export for backup
    When the first read of the staged backup upload fails after restart
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And a staged copy was kept for the retry
    And the backup failure reports the age of the verified copy

  @backup_staging
  Scenario: An abandoned capture that cannot be removed leaves remote backups recoverable
    Given the service has acknowledged a log export for backup
    When the service restarts and cannot remove an abandoned capture
    Then the verified backup contains the acknowledged logs
    And retry verified the original uploaded object
    And the backup failure reports the age of the verified copy

  @backup_staging
  Scenario: A replaced staged backup stays rejected across restarts
    Given the service has acknowledged a log export for backup
    When a retained backup is replaced during marker verification and the next good copy expires
    Then both restarts publish fresh verified copies of the acknowledged logs
    And the replacement object stays at the original key

  @backup_verification
  Scenario: An unmarked replacement stays ineligible after staging has been cleared
    Given the service has acknowledged a log export for backup
    When an interrupted upload is replaced with an earlier database before restart
    Then the staged copy of the rejected upload has been cleared
    And the rejected replacement stays unmarked at its original key
    And the verified backup contains the acknowledged logs

  Scenario: Local searches remain available during an R2 outage
    Given the service has acknowledged a log export for backup
    When I search for the acknowledged logs during an R2 outage
    Then ListLogs and the Logs page return the acknowledged records
