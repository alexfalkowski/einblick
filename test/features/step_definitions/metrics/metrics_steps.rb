# frozen_string_literal: true

Given('acknowledged metric points') do
  prepare_metric_replay
end

Given('an acknowledged gauge reading') do
  prepare_acknowledged_gauge
end

Given('an export with valid, invalid and unsupported metric points') do
  prepare_mixed_metric_export
end

Given('an export with missing metric collection times') do
  prepare_invalid_metric_export
end

Given('a metric export with identical and changed copies of a reading in separate resource groups') do
  prepare_duplicate_metric_groups
end

Given('two clients with different readings for the same metric point') do
  prepare_competing_metric_exports
end

Given('a stale histogram marker and a zero-count histogram with a nonzero sum') do
  prepare_empty_histogram_export
end

Given('a metric export with unsigned times and counts and a delta sum') do
  prepare_unsigned_metric_export
end

Given('acknowledged metric points and an empty replacement volume') do
  prepare_metric_snapshot
end

Given('acknowledged metric points outside retention') do
  prepare_expired_metric_points
end

Given('an acknowledged export of {int} expired gauge readings') do |count|
  export_expired_gauge_readings(count)
end

Given('two identical readings from different instrumentation scope schemas') do
  prepare_schema_scoped_export
end

When('Einblick collects a batch of its own metrics') do
  collect_einblick_metrics
end

When('a client exports metrics with its active trace context') do
  export_metrics_with_trace_context
end

When('the service restarts and reopens the metric storage') do
  reopen_metric_storage
end

When('the client replays a gauge and sends changed copies of the sum and histogram') do
  replay_changed_points
  inspect_metric_storage
end

When('the operator checks the stored metric points') do
  inspect_metric_storage
end

When('the client corrects the sum and retries only the zero-count histogram') do
  retry_corrected_histogram
  inspect_metric_storage
end

When('the client exports metrics while local storage cannot commit and retries after repair') do
  export_metrics_without_writable_disk
end

When('both clients export their readings concurrently and then retry') do
  export_competing_metrics
end

When('the client exports new readings with identical and changed copies of the gauge') do
  export_readings_with_gauge_copies
end

When('the client replays the same export after snapshot restore') do
  restore_metric_points
end

When('a verified snapshot covers those metrics and the client exports them again') do
  publish_and_expire_metrics
end

When('the client exports and replays both readings') do
  replay_schema_scoped_export
end

When('another expired metric export is acknowledged during snapshot upload and verification resumes') do
  verify_backup_with_late_metrics
end

When('the database rejects removal of the last metric resource after verification') do
  expire_metrics_with_referenced_resource
end

Then('the retry should succeed and store each supported metric point once') do
  expect(@response).to be_a(Einblick::OTLP.response_type('metrics')).and have_attributes(partial_success: nil)
  expect(@stored_points).to have_stored_metric_points(@request, @export_started_ns, @metric_inspected_ns)
end

Then('the complete supported metric points should be stored once') do
  expect(@stored_points).to have_stored_metric_points(@request, @export_started_ns, @metric_inspected_ns)
end

Then('I can query Einblick\'s goroutine count') do
  expect(@goroutine_buckets).to include(have_attributes(int_value: be_positive))
end

Then('trace search should show only the client metric export') do
  wait_for { recent_metric_export_trace_ids }.to include(@metric_export_trace_id)
  expect(recent_metric_export_trace_ids).to contain_exactly(@metric_export_trace_id)
end

Then('only the two changed metric points should be rejected') do
  expect(@original_response.partial_success).to be_nil
  expect(@response).to be_a(Einblick::OTLP.response_type('metrics'))
  expect(@response.partial_success.rejected_data_points).to eq(2)
  expect(@response.partial_success.error_message).to include('differs from the retained point')
end

Then('only the changed point should be rejected and replays should create no resource rows') do
  expect(@response).to have_attributes(
    partial_success: have_attributes(rejected_data_points: 1, error_message: include('differs from the retained point'))
  )
  expect(@stored_metric_resources).to eq(@request.resource_metrics.size)
end

Then('only the first committed readings should remain and replay successfully') do
  expect(@stored_points).to have_committed_metric_export(
    @competing_requests, @competing_responses, @retried_responses, @export_started_ns, @metric_inspected_ns
  )
end

Then('the response should reject three metric points and explain the causes') do
  expect(@response).to be_a(Einblick::OTLP.response_type('metrics'))
  expect(@response.partial_success.rejected_data_points).to eq(3)
  expect(@response.partial_success.error_message).to include('point timestamps', 'Exponential histograms')
end

Then('none of the exported metric points should be on disk') do
  expect(@stored_points).to be_empty
end

Then('the first export should reject one metric point') do
  expect(@original_response).to be_a(Einblick::OTLP.response_type('metrics'))
  expect(@original_response.partial_success).to have_attributes(rejected_data_points: 1)
end

Then('the failed metric commit should be retryable without leaving partial data') do
  expect(@failed_metric_response).to be_a(GRPC::BadStatus)
  expect(@failed_metric_response.code).to eq(GRPC::Core::StatusCodes::UNAVAILABLE)
  expect(@points_after_failure).to be_empty
  expect(@resources_after_failure).to eq(0)
end

Then('the expired metric points should have been reclaimed before the retry') do
  expect(@original_response.partial_success).to be_nil
  expect(@points_after_expiration).to be_empty
end

Then('both exports should be acknowledged') do
  expect(@original_response.partial_success).to be_nil
  expect(@response.partial_success).to be_nil
end

Then('only the late metric export should remain on the live volume') do
  expect(@original_response.partial_success).to be_nil
  expect(@response.partial_success).to be_nil
  expect(@captured_points).to be_empty
  expect(@stored_points).to have_stored_metric_points(@request, @export_started_ns, @metric_inspected_ns)
end

Then('the failed batch should leave {int} metric point(s) for a later pass') do |count|
  expect(@expiration_diagnostics).to include(a_hash_including('msg' => 'metric point expiration failed'))
  expect(@points_after_expiration.size).to eq(count)
end

Then('cleanup should report {int} expired metric points') do |count|
  expect(@expiration_diagnostics).to include(a_hash_including('msg' => 'expired metric points removed', 'records' => count))
end
