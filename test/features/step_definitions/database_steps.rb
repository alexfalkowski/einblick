# frozen_string_literal: true

Given('expiration is limited to {int} record(s) per transaction') do |size|
  configure_expiration_batch_size(size)
end

Given('expired logs, spans, metric points and deployments') do
  prepare_expired_signals
end

When('the server starts with an unusable database file') do
  with_stopped_server { attempt_database_start('unusable_database.yaml') }
end

When('the server starts with configuration {string}') do |config|
  attempt_database_start(config)
end

When('the server starts with an expiration batch size of {int}') do |size|
  start_with_expiration_batch_size(size)
end

When('local expiration runs without backups and the last metric resource cannot be removed') do
  expire_signals_locally
end

Then('startup should fail because the database file cannot be opened') do
  expect(@startup_status).to be_a(Process::Status), @startup_output
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('IO Error:', '.config', 'directory'), @startup_output
end

Then('startup should fail database path validation with {string}') do |rule|
  expect(@startup_status).to be_a(Process::Status), @startup_output
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('Config.DuckDB.Path', "failed on the '#{rule}' tag"), @startup_output
end

Then('startup should fail expiration batch size validation') do
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('Config.DuckDB.ExpirationBatchSize', "failed on the 'gt' tag"), @startup_output
end

Then('cleanup should report {int} expired metric points, {int} logs, {int} spans and {int} events') do |points, logs, spans, events|
  expect(@expiration_diagnostics).to include(
    a_hash_including('msg' => 'expired metric points removed', 'records' => points),
    a_hash_including('msg' => 'expired logs removed', 'records' => logs),
    a_hash_including('msg' => 'expired spans removed', 'records' => spans),
    a_hash_including('msg' => 'expired events removed', 'records' => events)
  )
end
