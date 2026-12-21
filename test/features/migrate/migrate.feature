@storage @migration @duckdb
Feature: Versioned local schema migrations
  Startup applies the binary's embedded migrations before serving clients.
  Restarts preserve records and failed migrations never advance the schema.

  Scenario: A fresh database compresses telemetry payloads on disk
    Given acknowledged logs in the current schema
    And acknowledged metric points
    And acknowledged spans that share their resource and scope
    And an acknowledged CloudEvent with extensions
    When the operator inspects the persisted telemetry payloads
    Then logs, histogram distributions, spans and events should use Zstandard compression
    And the binary log payloads should omit fields stored in separate columns
    And the binary metric payloads should omit fields stored in separate columns
    And the binary span payloads should omit fields stored in separate columns

  Scenario: Starting again leaves the applied migration and records unchanged
    Given acknowledged logs in the current schema
    When the server reopens an up-to-date schema
    Then migration history and stored records should be unchanged

  Scenario: Upgrade a telemetry-only database to support deployment events
    Given acknowledged logs in the current schema
    When the server upgrades the previous telemetry schema
    Then migration history should record schema version 4
    And the migration preserves stored telemetry and adds the events table

  Scenario: Reject a newer Goose schema without rewriting data or history
    When the server attempts to open a newer migration history
    Then startup should reject the newer migration history without changing storage

  Scenario: Roll back schema changes after a failed migration and retry after repair
    When a schema conflict interrupts migration and is repaired
    Then startup should fail without committing the migration's schema changes
    And migration history should record schema version 0 at the failure
    And the conflicting schema and unrelated data should remain intact
    And migration history should record schema version 4
    And the server should accept and persist a new log export
