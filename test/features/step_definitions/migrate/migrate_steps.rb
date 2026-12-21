# frozen_string_literal: true

Given('acknowledged logs in the current schema') do
  prepare_acknowledged_log_export
  expect(@response.partial_success).to be_nil
end

When('the server reopens an up-to-date schema') do
  reopen_current_schema
end

When('the operator inspects the persisted telemetry payloads') do
  inspect_payload_compression
end

Then('logs, histogram distributions, spans and events should use Zstandard compression') do
  expect(@payload_compression).to eq(
    'logs.message' => ['ZSTD'], 'logs.content' => ['ZSTD'], 'spans.content' => ['ZSTD'],
    'metric_points.distribution' => ['ZSTD'], 'events.content' => ['ZSTD'], 'events.extensions' => ['ZSTD']
  )
end

Then('the binary log payloads should omit fields stored in separate columns') do
  expect(@log_payloads).not_to be_empty
  omitted = have_attributes(
    time_unix_nano: 0, observed_time_unix_nano: 0, severity_number: :SEVERITY_NUMBER_UNSPECIFIED, trace_id: '', span_id: '', body: nil
  )
  expect(@log_payloads).to all(omitted)
end

Then('the binary metric payloads should omit fields stored in separate columns') do
  numbers, histograms = @metric_payloads.partition { |point| point.is_a?(Opentelemetry::Proto::Metrics::V1::NumberDataPoint) }
  expect(numbers).not_to be_empty
  expect(histograms).not_to be_empty
  expect(@metric_payloads).to all(have_attributes(time_unix_nano: 0, flags: 0, attributes: be_empty))
  expect(numbers).to all(have_attributes(value: nil))
  expect(histograms).to all(have_attributes(start_time_unix_nano: 0, count: 0, explicit_bounds: be_empty, bucket_counts: be_empty))
end

Then('the binary span payloads should omit fields stored in separate columns') do
  expect(@span_payloads).not_to be_empty
  omitted = have_attributes(
    trace_id: '', span_id: '', parent_span_id: '', name: '', kind: :SPAN_KIND_UNSPECIFIED, start_time_unix_nano: 0, end_time_unix_nano: 0
  )
  expect(@span_payloads).to all(omitted)
  expect(@span_payloads.filter_map(&:status)).to all(have_attributes(code: :STATUS_CODE_UNSET))
end

When('the server upgrades the previous telemetry schema') do
  upgrade_telemetry_schema
end

Then('the migration preserves stored telemetry and adds the events table') do
  expect(@schema_data_after).to eq(@schema_data_before)
  expect(@stored_events_after_upgrade).to be_empty
end

When('the server attempts to open a newer migration history') do
  attempt_future_migration
end

When('a schema conflict interrupts migration and is repaired') do
  recover_conflicting_migration
end

Then('migration history should record schema version {int}') do |version|
  expect(@migration_history).to eq((0..version).map { |number| [number] })
end

Then('migration history and stored records should be unchanged') do
  expect(@schema_data_after).to eq(@schema_data_before)
  expect(@migration_history_after).to eq(@migration_history_before)
end

Then('startup should reject the newer migration history without changing storage') do
  expect(@startup_status).not_to be_success, @startup_output
  version = @migration_history_before.last.fetch(1)
  expect(@startup_output).to include("migrate: unsupported storage schema version #{version}")
  expect(@schema_data_after).to eq(@schema_data_before)
  expect(@migration_history_after).to eq(@migration_history_before)
end

Then("startup should fail without committing the migration's schema changes") do
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('migration', 'logs')
  expect(@failed_schema_tables).to be_empty
  expect(@failed_schema_sequences).to be_empty
end

Then('migration history should record schema version {int} at the failure') do |version|
  expect(@failed_migration_history).to eq([[version]])
end

Then('the conflicting schema and unrelated data should remain intact') do
  expect(@failed_schema_conflict).to eq([['preserved']])
  expect(@migration_probe).to eq([['preserved']])
end

Then('the server should accept and persist a new log export') do
  expect(@response).to be_a(Opentelemetry::Proto::Collector::Logs::V1::ExportLogsServiceResponse)
  expect(@response.partial_success).to be_nil
  expect(@stored_logs).to have_stored_log_export(@request)
end
