# frozen_string_literal: true

Given('the replacement data volume is empty') do
  prepare_restore_volume
end

Given('acknowledged logs and an empty replacement volume') do
  prepare_snapshot
  prepare_restore_volume
end

Given('an acknowledged trace and an empty replacement volume') do
  prepare_trace_snapshot
  prepare_restore_volume
end

Given('the service has acknowledged a deployment event for backup') do
  prepare_deployment_snapshot
end

When('the operator starts from R2 with older completed and newer unfinished snapshots present') do
  restore_latest_backup
end

When('the operator restores the latest snapshot and the producer replays the deployment event') do
  restore_deployment_snapshot
end

When('the operator publishes with {string} and restores with the default compression') do |compressor|
  restore_after_compression_change(compressor)
end

When('the operator starts with an unused backup prefix') do
  start_without_previous_backup
end

When('the operator starts with only marked .duckdb and .duckdb.zst snapshots') do
  start_with_retired_backups
end

When("the operator starts with the only completed snapshot dated ahead of the replacement host's clock") do
  restore_future_backup
end

When('the operator starts with a database symlink whose target is missing') do
  start_with_dangling_database_link
end

When('the operator restarts with an intact database behind a symlink while R2 is unavailable') do
  reopen_linked_database
end

When('the operator restarts after a restore is interrupted during download') do
  restore_after_interruption
end

When(/^the operator starts recovery and (.+)$/) do |failure|
  restore_with_failure(failure)
end

Then('the published snapshot has suffix {string} and stream identifier {string}') do |suffix, identifier|
  expect(@restore_key).to end_with(suffix)
  expect(@snapshot_stream_header).to eq("\xff\x06\x00\x00#{identifier}".b)
end

Then('the restored service serves the original logs with no staged restore file') do
  expect(@restored_response.code).to eq(200)
  expect(restore_response_logs(@restored_response)).to match_array(log_query_records(@request))
  expect(@restored_rows).to eq(@stored_logs)
  expect(@staged_restore_files).to be_empty
  log format('Restore to readiness: %<seconds>.3f s, %<bytes>d snapshot bytes, %<logs>d recovered logs',
             seconds: @restore_elapsed, bytes: @snapshot_size, logs: @restored_rows.size)
end

Then('the replay succeeds and the original deployment event is stored once') do
  expect(@restored_deployment_code).to be_between(200, 299)
  expect(@source_deployment_rows.length).to eq(1)
  expect(JSON.parse(@source_deployment_rows.first.last)).to eq(@deployment_for_restore.fetch('data'))
  expect(@restored_deployment_rows).to eq(@source_deployment_rows)
end

Then('the intact database still serves those logs when R2 is unavailable on restart') do
  expect(@reopened_response.code).to eq(200)
  expect(restore_response_logs(@reopened_response)).to match_array(log_query_records(@request))
end

Then('the recovered service accepts another export without reporting a missing backup') do
  expect(@reopened_backup_log).not_to include('No completed DuckDB snapshot found in R2')
  expect(@recovered_export).to be_a(Einblick::OTLP.response_type('logs'))
  expect(@recovered_export.partial_success).to be_nil
end

Then('the service is ready with an empty database') do
  expect(@initial_backup_keys).to be_empty
  expect(@restored_rows).to be_empty
end

Then('the service publishes a new Zstandard backup from an empty database') do
  expect(@restored_rows).to be_empty
  expect(@snapshot_key).to end_with('.duckdb.zstd')
  expect(@snapshot_marker).to eq(@expected_snapshot_marker)
  expect(@snapshot_rows).to be_empty
end

Then('startup reports that R2 has no completed snapshot') do
  records = @backup_log.each_line.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
  diagnostic = { 'level' => 'info', 'msg' => 'No completed DuckDB snapshot found in R2', 'component' => 'backup' }
  expect(records).to include(a_hash_including(diagnostic))
end

Then('there was no live database or readiness during the interrupted download') do
  expect(@interrupted_restore_bytes).to be_between(1, @snapshot_size - 1)
  expect(@live_file_during_restore).to be(false)
  expect(@ready_during_restore).to be(false)
end

Then('startup fails without installing a database and reports {string}') do |diagnostic|
  expect(@startup_status).to be_a(Process::Status)
  expect(@startup_status).not_to be_success
  expect(@startup_output).to include('DuckDB restore failed', diagnostic)
  expect(@startup_output).not_to include('No completed DuckDB snapshot found in R2')
  expect(@live_file_after_failure).to be(false)
  expect(@staged_restore_files).to be_empty
end

Then('the database symlink still points to its missing target') do
  expect(@database_link_after_start).to eq(@missing_database_link_target)
end
