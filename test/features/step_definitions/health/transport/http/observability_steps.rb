# frozen_string_literal: true

When('the system requests the {string} with HTTP') do |name|
  opts = {
    headers: { request_id: SecureRandom.uuid },
    read_timeout: 10, open_timeout: 10
  }

  @response = Nonnative.observability.send(name, opts)
end

When('I observe a scheduled DuckDB health check') do
  observe_duckdb_health_check
end

Then('the system should respond with a healthy status with HTTP') do
  expect(@response.code).to eq(200)
  expect(@response.body.strip).to eq('SERVING')
end

Then('trace search should contain no SQL spans from the health check') do
  wait_for { retained_span_names }.to include('GET /traces', 'sql.conn.query', 'sql.rows')
  expect(health_check_sql_spans).to be_empty
end

Then('DuckDB operation metrics should exclude the health check') do
  expect(@metrics_after_health_check).not_to have_recorded_duckdb_rows_since(@metrics_before_health_check)
  expect(duckdb_metrics).to have_recorded_duckdb_rows_since(@metrics_after_health_check)
end

Then('the system should respond with metrics') do
  expect(@response.code).to eq(200)
  expect(@response.body).to include('go_info')
end

Then('the system should respond with DuckDB metrics') do
  expect(@response.body).to have_duckdb_metric('einblick_db_sql_connection_open')
  expect(@response.body).to have_duckdb_metric('einblick_db_client_operation_duration_seconds_count')
end
