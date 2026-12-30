# frozen_string_literal: true

Given('a representative log export for a unique service') do
  prepare_queryable_log_export
end

Given('a log export containing {int} records') do |count|
  prepare_queryable_log_export do |records|
    records.replace(Array.new(count) { Opentelemetry::Proto::Logs::V1::LogRecord.new(body: { string_value: SecureRandom.uuid }) })
  end
end

Given('a log export with a {int} byte body') do |size|
  prepare_queryable_log_export { |records| records.first.body.string_value = 'x' * size }
end

Given('the transport rejected the {string} export with {string} without logging its payload') do |compression, status|
  response = export_telemetry('logs', @payload, compression: compression)
  expect(response).to be_a(GRPC::BadStatus)
  expect(response.code).to eq(GRPC::Core::StatusCodes.const_get(status))
  output = File.read('reports/server.log', nil, @receipt_offset)
  expect(output).to exclude_telemetry_payload(@signal, @export_marker).and exclude_log_payload(@request)
end

Given('a log export with these timestamps in nanoseconds') do |table|
  prepare_log_times(table.hashes)
end

Given('a log export with every supported body type and optional context') do
  prepare_log_bodies
end

Given('a log export with {string} and no records') do |context|
  prepare_record_free_log_export(context)
end

Given('acknowledged local logs') do
  prepare_log_export_on_empty_database
  expect(@response).to be_a(Opentelemetry::Proto::Collector::Logs::V1::ExportLogsServiceResponse)
  expect(@response.partial_success).to be_nil
  expect(@stored_logs).to have_stored_log_export(@request)
end

Given('a later write conflict rolled back a multi-resource log export with {string}') do |status|
  prepare_conflicting_log_export
  export_with_log_write_conflict
  expect(@response).to be_a(GRPC::BadStatus)
  expect(@response.code).to eq(GRPC::Core::StatusCodes.const_get(status))
  reopen_log_storage('graceful')
  expect(@stored_logs).to be_empty
  expect(@storage_snapshot_after).to eq(@storage_snapshot_before)
end

Given('a malformed log export has been rejected') do
  export_malformed_logs
  expect(@response).to be_a(GRPC::BadStatus)
  expect(@response.code).to eq(GRPC::Core::StatusCodes::INTERNAL)
end

Given('a log export was rejected while local storage was unwritable') do
  prepare_rejected_log_export
  expect(@response).to be_a(GRPC::BadStatus)
  expect(@response.code).to eq(GRPC::Core::StatusCodes::UNAVAILABLE)
end

Given('a local database with unrelated data and no log tables') do
  prepare_log_database
end

When('the client retries the same export after repair') do
  @response = export_telemetry('logs', @payload, compression: 'none')
end

When('the client exports the same logs twice') do
  export_duplicate_logs
end

When('the client exports logs without a writable local disk') do
  export_without_writable_disk
end

When('the server initializes a database without log tables') do
  initialize_log_database
end

When('the client exports and queries logs on sampled and unsampled traces') do
  collect_request_diagnostics
end

Then('the complete export and its timestamps should be queryable after a/an {string} restart') do |mode|
  read_export_after_restart(mode)
  expect(@query_logs).to have_queried_logs([@request], @expected_query_records, @query_receipt_windows)
end

Then('the complete log export should survive a/an {string} restart') do |mode|
  reopen_log_storage(mode)
  expect(@stored_logs).to have_stored_log_export(@request)
end

Then('the complete log export should be stored') do
  inspect_log_storage
  expect(@stored_logs).to have_stored_log_export(@request)
end

Then('both log exports should succeed without partial success') do
  expect(@responses).to all(be_a(Opentelemetry::Proto::Collector::Logs::V1::ExportLogsServiceResponse))
  expect(@responses.map(&:partial_success)).to all(be_nil)
end

Then('the query should return {int} copies of the complete export after a graceful restart') do |copies|
  read_export_after_restart('graceful', copies: copies)
  expect(@query_logs).to have_queried_logs([@request], @expected_query_records, @query_receipt_windows)
end

Then('stored log timestamps should follow the log time policy') do
  expect(@stored_logs).not_to be_empty
  expect(@stored_logs).to all(have_log_times(@export_started_ns, @storage_inspected_ns))
end

Then('stored logs and their resource and scope context should be unchanged') do
  reopen_log_storage('graceful')
  expect(@stored_logs).to be_empty
  expect(@storage_snapshot_after).to eq(@storage_snapshot_before)
end

Then('the new and previously acknowledged logs should survive a graceful restart') do
  reopen_log_storage('graceful')
  expect(@stored_logs).to have_stored_log_export(@request)
  expect(@storage_snapshot_after.fetch('logs')).to include(*@storage_snapshot_before.fetch('logs'))
  expect(@storage_snapshot_after.fetch('log_scopes')).to include(*@storage_snapshot_before.fetch('log_scopes'))
  expect(@storage_snapshot_after.fetch('log_resources')).to include(*@storage_snapshot_before.fetch('log_resources'))
end

Then('only stored records should have timestamps and allocated resource and scope context') do
  expect(@stored_logs).not_to be_empty
  expect(@stored_logs).to all(have_log_times(@export_started_ns, @storage_inspected_ns))
  expect(@storage_snapshot_after).to have_log_storage_growth(@request, @storage_snapshot_before)
end

Then('diagnostics should report the committed log count without exposing telemetry') do
  output = File.read('reports/server.log', nil, @receipt_offset)
  expect(output).to have_log_commit(@request)
  expect(output).to exclude_telemetry_payload(@signal, @export_marker).and exclude_log_payload(@request)
end

Then('local diagnostics should report the exact committed log count') do
  expect(File.read('reports/server.log', nil, @receipt_offset)).to have_log_commit(@request)
end

Then('the log export should fail with {string} without exposing its payload') do |status|
  expect(@response).to be_a(GRPC::BadStatus)
  expect(@response.code).to eq(GRPC::Core::StatusCodes.const_get(status))
  expect(@failure_output).to include('log export failed', 'logs: commit')
  expect(@failure_output).not_to have_log_commit
  expect(@failure_output).to exclude_log_payload(@request)
end

Then('log storage should be initialized without changing unrelated data') do
  expect(@migration_result).to eq([[1, 'preserved']])
end

Then('stdout and searchable logs should contain one summary per sampled success') do
  [@local_messages, @searchable_messages].each do |messages|
    expect(messages.fetch(@sampled_export_id)).to eq(["grpc: #{Einblick::OTLP::SERVICES.fetch('logs').fetch(:path)}"])
    expect(messages.fetch(@sampled_query_id)).to eq(['http: einblick.v1.Service/ListLogs'])
    expect(messages).not_to have_key(@unsampled_export_id)
    expect(messages).not_to have_key(@unsampled_query_id)
  end
end

Then('the unsampled query failure should be visible in both destinations') do
  [@local_messages, @searchable_messages].each do |messages|
    expect(messages.fetch(@failed_query_id)).to include('log query failed', 'http: einblick.v1.Service/ListLogs')
  end
end

Then('the marked log receipt should stay on stdout') do
  expect(@local_messages.fetch(@self_export_request_id)).to eq(['log export committed'])
  expect(@searchable_messages).not_to have_key(@self_export_request_id)
end
