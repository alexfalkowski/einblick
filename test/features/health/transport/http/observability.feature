Feature: Observability

  Observability is a measure of how well internal states of a system can be inferred by knowledge of its external outputs.

  Scenario: Health with HTTP
    When the system requests the "health" with HTTP
    Then the system should respond with a healthy status with HTTP

  Scenario: Liveness with HTTP
    When the system requests the "liveness" with HTTP
    Then the system should respond with a healthy status with HTTP

  Scenario: Readiness with HTTP
    When the system requests the "readiness" with HTTP
    Then the system should respond with a healthy status with HTTP

  @prometheus_metrics @duckdb
  Scenario: Scheduled DuckDB health checks stay out of operation telemetry
    When I observe a scheduled DuckDB health check
    Then trace search should contain no SQL spans from the health check
    And DuckDB operation metrics should exclude the health check

  @prometheus_metrics @duckdb
  Scenario: Metrics
    When the system requests the "metrics" with HTTP
    Then the system should respond with metrics
    And the system should respond with DuckDB metrics
