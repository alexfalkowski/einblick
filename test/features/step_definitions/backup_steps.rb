# frozen_string_literal: true

Given('the service has acknowledged a log export for backup') do
  prepare_snapshot
end

Given('the R2 circuit breaker opens after one failure with a backup retry delay of {int}s') do |seconds|
  @backup_config_path = backup_breaker_config
  configure_backup_retry_delay(seconds)
end

Given('acknowledged logs with a backup retry delay of {int}s') do |seconds|
  prepare_snapshot
  configure_backup_retry_delay(seconds)
end

Given('acknowledged logs outside the configured local retention window') do
  prepare_expired_backup_logs
end

Given('the service has acknowledged expired logs and deployment events on both sides of the retention cutoff') do
  prepare_backup_deployment_events
end

Given('the service has acknowledged logs in a database large enough for multipart backup') do
  prepare_multipart_snapshot
end

When('ordinary and self-exported log batches commit before the backup is verified') do
  publish_snapshot_and_find_diagnostics
end

When('ordinary and self-exported log batches encounter a write conflict') do
  reject_export_and_find_diagnostics
end

When('another expired export arrives during an interrupted backup and verification fails before succeeding on retry') do
  resume_backup_across_retention
end

When('a second expired trace arrives during upload and the interrupted backup is verified') do
  verify_backup_with_late_trace
end

When('another expired deployment event arrives during an interrupted backup') do
  verify_backup_with_late_event
end

When('the service retries a marked backup whose read-back fails and then succeeds after switching to {string}') do |compressor|
  resume_marked_backup_across_retention(compressor)
end

When('a committed upload is verified after its staged copy becomes unreadable') do
  recover_from_unreadable_expiration_snapshot
end

When('the service publishes a backup and restarts with group-accessible staging') do
  publish_and_reopen_snapshot
end

When('the service restarts after an interrupted snapshot upload') do
  reconcile_interrupted_snapshot
end

When('R2 recovers while an overdue staged backup is waiting to retry') do
  recover_overdue_snapshot
end

When('the service restarts with a staged backup captured {int} seconds ahead of its clock') do |seconds|
  recover_future_staged_snapshot(seconds)
end

When('R2 listing fails on the pass after a future-dated staged backup verifies') do
  observe_failed_followup_listing
end

When('staging changes before the follow-up capture with the remote backup {string}') do |state|
  observe_failed_followup_capture(state)
end

When("the future backup's marker becomes unreadable while the previous backup is overdue") do
  capture_with_unreadable_future_marker
end

When('the future backup is {string} after the clock catches up and the retry fails during {string}') do |state, operation|
  observe_retry_after_clock_catches_up(state, operation)
end

When("the fresh upload succeeds on retry while the future backup's marker is unreadable") do
  retry_fresh_upload_with_unreadable_marker
end

When('the operator resets the database and backup prefix after an interrupted upload') do
  reset_after_interrupted_snapshot
end

When('a staged snapshot is damaged after a failed upload and the service restarts') do
  replace_damaged_snapshot
end

When('the verification download is damaged and the service retries after restart') do
  recover_failed_verification
end

When('a marker download is damaged during staged retry and the service restarts again') do
  recover_after_corrupt_marker_download
end

When('the database object expires before its marker and the service restarts') do
  replace_missing_snapshot
end

When('the client exports logs after a restart with unusable backup staging') do
  export_with_unusable_staging
end

When('the staging directory is replaced before capture') do
  replace_staging_before_capture
end

When('the service encounters an abandoned capture while running') do
  recover_abandoned_capture
end

When('the service resumes a committed upload with damaged staging and discovery is unavailable') do
  reconcile_upload_with_damaged_staging
end

When('the staging directory is replaced during backup verification') do
  replace_staging_during_publication
end

When('a future-dated pair is present in the R2 prefix') do
  publish_with_future_backup_present
end

When('the service restarts after R2 temporarily rejects canceling an interrupted upload') do
  stop_and_retry_multipart_upload
end

When('the staged database is lost and an older backup marker is unreadable on restart') do
  reconcile_after_staging_loss
end

When('the committed snapshot is corrupt and the service restarts after losing staging') do
  replace_corrupt_committed_upload
end

When('staging is lost and the newest committed upload is unreadable on restart') do
  recover_older_upload_when_newest_is_unreadable
end

When('the service restarts with a corrupt verification marker and {word} staging') do |staging|
  replace_backup_with_corrupt_marker(staging)
end

When('staging is lost and the committed upload expires while verifying the {string}') do |object|
  replace_upload_expiring_during_recovery(object)
end

When('staging is lost and the committed upload is replaced while verifying the {string}') do |object|
  replace_upload_changed_during_recovery(object)
end

When('the next backup check finds a committed upload with staging unavailable') do
  verify_upload_with_unavailable_staging
end

When('the worker cannot clean up an older staged backup during retry') do
  recover_after_staged_cleanup_fails
end

When("an older staged backup's marker is unreadable on restart with the circuit breaker enabled") do
  recover_after_unreadable_staged_retry
end

When('the first read of the staged backup upload fails after restart') do
  recover_after_transient_staged_read
end

When('the service restarts and cannot remove an abandoned capture') do
  recover_after_abandoned_cleanup_fails
end

When('a retained backup is replaced during marker verification and the next good copy expires') do
  reject_replaced_staged_backup_after_restart
end

When('an interrupted upload is replaced with an earlier database before restart') do
  reject_unmarked_replacement_after_restart
end

When('I search for the acknowledged logs during an R2 outage') do
  search_logs_during_backup_outage
end

Then('only the late trace should remain on the live volume') do
  expect(@captured_spans_after_backup).to be_empty
  expect(@late_spans_after_backup).to have_stored_trace_export(@request, @export_started_ns..@trace_acknowledged_ns)
end

Then('both exports remain on disk after the failed verification') do
  expect(@keys_after_failed_verification).to eq(@interrupted_snapshot_keys)
  expect(@keys_after_failed_verification.grep(/\.sha256\z/)).to be_empty
  expect(@live_after_failed_verification).to eq(@first_expired_times + @late_expired_times)
end

Then('both exports and the staged copy remain after the marked backup fails verification') do
  expect(@backup_log_after_failed_verification).to include('remote object checksum verification failed')
  expect(@live_after_failed_verification).to eq(@first_expired_times + @late_expired_times)
  expect(@retained_staging.map { |path| File.basename(path) }).to eq([File.basename(@interrupted_snapshot_keys.fetch(0))])
end

Then('only the covered export expires after the marked backup verifies') do
  expect(@keys_after_marked_retry).to match_array(@keys_after_failed_verification)
  expect(@live_after_first_verification).to eq(@late_expired_times)
end

Then('each export expires only after a verified backup covers it') do
  expect(@first_expiration_snapshot).to eq(@first_expired_times)
  expect(@live_after_first_verification).to eq(@late_expired_times)
  expect(@second_expiration_snapshot).to eq(@late_expired_times)
  expect(@live_after_second_verification).to be_empty
end

Then('the first verified backup leaves the retained and late deployment events on disk') do
  expect(@event_ids_after_first_backup).to match_array([@retained_deployment.fetch('id'), @late_deployment.fetch('id')])
  expect(@logs_after_first_event_backup).to be_empty
end

Then('the next verified backup removes only the late expired deployment event') do
  expect(@event_ids_after_second_backup).to eq([@retained_deployment.fetch('id')])
end

Then('the worker skips expiration, clears staging, and keeps both exports') do
  expect(@backup_log_after_skipping_expiration).to include('log expiration skipped')
  expect(@staging_after_skipping_expiration).to be_empty
  expect(@live_after_skipping_expiration).to eq(@first_expired_times + @late_expired_times)
end

Then('the next verified backup covers both exports so they can expire') do
  expect(@second_expiration_snapshot).to eq(@first_expired_times + @late_expired_times)
  expect(@live_after_second_verification).to be_empty
end

Then(/^the verified backup( from the original upload)? contains the acknowledged logs$/) do |original|
  expect(@interrupted_snapshot_keys).to contain_exactly(@snapshot_key) if original
  expect(@snapshot_rows).to eq(@stored_logs)
  expect(@snapshot_marker).to eq(@expected_snapshot_marker)
  expect(@snapshot_keys).to contain_exactly(@snapshot_key, "#{@snapshot_key}.sha256")
end

Then('the restart reuses the completed Zstandard backup') do
  expect(@snapshot_key).to end_with('.duckdb.zstd')
  expect(@snapshot_keys).to match_array(@original_snapshot_keys)
end

Then('the staged backup is verified on its own without another restart') do
  expect(@resumed_snapshot_keys).to contain_exactly(@staged_snapshot_key, "#{@staged_snapshot_key}.sha256")
end

Then('the service discovered the backup ahead of its clock and reported its capture time') do
  expect(@staged_discovery_at).to be < @staged_capture_time
  verified = local_backup_diagnostics('DuckDB backup verified', @staged_verification_log)
  expect(verified).to include(a_hash_including('captured_at' => @staged_capture_time.iso8601, 'age' => a_string_matching(/\S/)))
end

Then("the failure reports that backup's capture time and age") do
  expect(@followup_failure).to include(
    'last_verified_at' => @staged_capture_time.iso8601,
    'last_verified_age' => a_string_starting_with('-')
  )
end

Then('the failure omits the last verified capture time and age') do
  expect(@followup_failure.keys & %w[last_verified_at last_verified_age]).to be_empty
end

Then('the next failure after the clock catches up reports the older verified backup') do
  expect(@retry_failure).to include(
    'error' => a_string_including('(503)'),
    'last_verified_at' => @previous_capture.iso8601,
    'last_verified_age' => a_string_matching(/\A\d/)
  )
end

Then("the verification log reports the retried upload's capture time") do
  expect(@snapshot_key).to eq(@rejected_upload)
  verified = local_backup_diagnostics('DuckDB backup verified').last
  captured = Time.iso8601(verified.fetch('captured_at'))
  expect(@snapshot_key).to include(captured.utc.strftime('%Y%m%dT%H%M%S.%9NZ'))
  expect(verified.fetch('age')).to match(/\A\d/)
end

Then(/^the same run should verify the staged backup and capture the next one (before|after) it$/) do |order|
  expect(@resumed_snapshot_keys).to contain_exactly(@staged_snapshot_key, "#{@staged_snapshot_key}.sha256")
  expect(@fresh_capture_window).to cover(@fresh_capture_time)
  if order == 'after'
    expect(@fresh_capture_time).to be > @staged_capture_time
  else
    expect(@fresh_capture_time).to be < @staged_capture_time
  end
end

Then('the backup workspace is clear') do
  expect(@staged_snapshots).to be_empty
end

Then('the object uploaded before the interruption had no verification marker') do
  expect(@interrupted_snapshot_keys).to contain_exactly(@snapshot_key)
end

Then('the new backup prefix contains a verified copy of the empty database') do
  expect(@snapshot_rows).to be_empty
  expect(@snapshot_marker).to eq(@expected_snapshot_marker)
  expect(@snapshot_keys).to contain_exactly(@snapshot_key, "#{@snapshot_key}.sha256")
end

Then('the verified backup has a new identity') do
  expect(@invalid_snapshot_key).to end_with('.duckdb.zstd')
  expect(@snapshot_key).not_to eq(@invalid_snapshot_key)
end

Then('a staged copy was kept for the retry') do
  expect(@retained_staging.size).to eq(1)
end

Then('the verified backup replaces the missing database object with a new capture') do
  expect(@snapshot_key).not_to eq(@missing_snapshot_key)
end

Then('the interrupted upload had committed a multipart snapshot') do
  expect(@snapshot_completion_method).to eq('POST')
end

Then('the backup worker reports the staging failure') do
  expect(@backup_log).to include('snapshot staging requires a directory')
end

Then('the backup prefix is empty') do
  expect(@snapshot_keys).to be_empty
end

Then('the replacement staging directory and backup prefix stay empty') do
  expect(@staged_snapshots).to be_empty
  expect(@snapshot_keys).to be_empty
end

Then('the replacement staging directory stays empty') do
  expect(@staged_snapshots).to be_empty
end

Then('the replacement object stays at the original key') do
  expect(@preserved_snapshot).to eq(@replacement_snapshot)
end

Then('the staged copy of the rejected upload has been cleared') do
  expect(@discarded_staging).to be_empty
end

Then('the rejected replacement stays unmarked at its original key') do
  expect(@preserved_snapshot).to eq(@replacement_snapshot)
  expect(@rejected_upload_unmarked).to be(true)
end

Then('both restarts publish fresh verified copies of the acknowledged logs') do
  expect(@first_replacement).to include(rows: @stored_logs, marker: @first_replacement.fetch(:expected_marker))
  expect(@first_replacement.fetch(:keys)).to contain_exactly(@first_replacement.fetch(:key), "#{@first_replacement.fetch(:key)}.sha256")
  expect(@snapshot_key).not_to eq(@first_replacement.fetch(:key))
  expect(@snapshot_rows).to eq(@stored_logs)
  expect(@snapshot_marker).to eq(@expected_snapshot_marker)
  expect(@snapshot_keys).to contain_exactly(@snapshot_key, "#{@snapshot_key}.sha256")
end

Then('retry verified the original uploaded object') do
  expect(@interrupted_snapshot_keys).to contain_exactly(@snapshot_key)
end

Then('the operator is told expiration was skipped because the staged checksum differs') do
  expect(@backup_log.lines).to include(a_string_including('log expiration skipped', 'staged snapshot checksum mismatch'))
end

Then('the backup failure reports the age of the verified copy') do
  capture = { 'last_verified_at' => a_string_matching(/\S/), 'last_verified_age' => a_string_matching(/\S/) }
  expect(local_backup_diagnostics('DuckDB backup failed')).to include(a_hash_including(capture))
end

Then('the retry failure reports the newer verified capture') do
  failure = { 'last_verified_at' => @newer_capture_time, 'error' => a_string_including('(503)') }
  expect(local_backup_diagnostics('DuckDB backup failed')).to include(a_hash_including(failure))
end

Then('the unfinished upload was aborted before a marker could appear') do
  expect(@uploads_before_stop.map(&:first)).to contain_exactly(@snapshot_key)
  expect(@uploads_after_stop).to be_empty
  expect(@objects_after_stop).to be_empty
end

Then('the corrupt upload remains unmarked at its original key') do
  expect(@corrupt_snapshot_remains).to be(true)
  expect(@corrupt_snapshot_marked).to be(false)
end

Then('the corrupt marker and its database remain at their original keys') do
  expect(@preserved_pair).to eq(@corrupt_pair)
end

Then('ListLogs and the Logs page return the acknowledged records') do
  records = log_query_records(@request)
  expect(@backup_query_response.code).to eq(200)
  page = Einblick::V1::ListLogsResponse.decode_json(@backup_query_response.body)
  expect(page.logs.map(&:record)).to match_array(records)
  expect(@backup_site_response.code).to eq(200)
  messages = records.sort_by(&:time_unix_nano).reverse.map { |record| record.body.string_value }
  expect(@backup_site_response).to show_log_messages(*messages)
end

Then('both log destinations and the trace waterfall should show the verified backup') do
  expect(@backup_log).to include('DuckDB backup verified')
  expect(@backup_diagnostics).to include('DuckDB backup verified')
  expect(@backup_trace).to show_backup_waterfall
end

Then('only the ordinary log batch has a searchable commit') do
  expect([@ordinary_export_response, @self_export_response]).to all(be_a(Einblick::OTLP.response_type('logs')))
  export = "grpc: #{Einblick::OTLP::SERVICES.fetch('logs').fetch(:path)}"
  expect(@backup_log).to have_log_commit(@request)
  expect(@backup_log).to have_local_diagnostic(export, @ordinary_request_id)
  expect(@backup_log).to have_local_diagnostic('log export committed', @self_export_request_id)
  expect(@backup_log).not_to have_local_diagnostic(export, @self_export_request_id)
  expect(@backup_diagnostics).not_to include('log export committed')
  commits = searchable_diagnostic_attributes(export)
  expect(commits).to include(a_hash_including('request_id' => @ordinary_request_id, 'component' => 'logs', 'code' => 'OK'))
  expect(commits).not_to include(a_hash_including('request_id' => @self_export_request_id))
end

Then('failed log queries are searchable in Einblick') do
  expect(@diagnostic_query.code).to eq(200)
  expect(@invalid_diagnostic_query.code).to eq(400)
  query = 'http: einblick.v1.Service/ListLogs'
  request_id = @diagnostic_query.headers.fetch(:request_id)
  expect(@backup_log).to have_local_diagnostic(query, request_id)
  expect(searchable_diagnostic_attributes(query)).to include(a_hash_including('request_id' => request_id, 'component' => 'logs'))
  expect(@backup_log).to have_local_diagnostic('log query failed', @invalid_diagnostic_query.headers.fetch(:request_id))
  expect(@backup_diagnostics).to include('log query failed')
end

Then('only the ordinary export failure is searchable in Einblick') do
  expect(@ordinary_export_response).to be_a(GRPC::BadStatus)
  expect(@ordinary_export_response.code).to eq(GRPC::Core::StatusCodes::UNAVAILABLE)
  expect(@self_export_response).to be_a(GRPC::BadStatus)
  expect(@self_export_response.code).to eq(GRPC::Core::StatusCodes::UNAVAILABLE)
  failure = 'log export failed'
  expect(@backup_log).to have_local_diagnostic(failure, @ordinary_request_id)
  expect(@backup_log).to have_local_diagnostic(failure, @self_export_request_id)
  expect(@backup_log).not_to have_log_commit
  attributes = {
    'request_id' => @ordinary_request_id,
    'component' => 'logs',
    'exception.message' => a_string_including('Constraint Error')
  }
  expect(searchable_diagnostic_attributes(failure)).to contain_exactly(a_hash_including(attributes))
end
