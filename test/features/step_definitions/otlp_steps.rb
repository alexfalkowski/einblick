# frozen_string_literal: true

Given('a representative local {word} export') do |signal|
  prepare_representative_export("#{signal}s")
end

Given('an empty {word} export') do |signal|
  signal = "#{signal}s"
  prepare_export(signal, Einblick::OTLP.request_type(signal).new)
end

Given('a malformed {word} export') do |signal|
  signal = "#{signal}s"
  prepare_export(signal, Einblick::OTLP.request_type(signal).new)
  @payload = "\xff".b
end

When('the client exports {word} using {string} compression') do |signal, compression|
  @response = export_telemetry(signal, @payload, compression: compression)
end

When('the database rejects a repeated metric name from the export') do
  export_repeated_metric_names
end

When('the database rejects a repeated span name from the export') do
  export_repeated_span_names
end

When('a valid empty export follows') do
  @malformed_response = @response
  prepare_export(@signal, Einblick::OTLP.request_type(@signal).new)
  @response = export_telemetry(@signal, @payload)
end

Then('the {word} export should succeed without partial success') do |signal|
  expect(@response).to be_a(Einblick::OTLP.response_type("#{signal}s"))
  expect(@response.partial_success).to be_nil
end

Then('the {word} export should succeed without exposing its payload') do |signal|
  expect(@response).to be_a(Einblick::OTLP.response_type("#{signal}s")).and have_attributes(partial_success: nil)
  expect(File.read('reports/server.log', nil, @receipt_offset)).to exclude_telemetry_payload(@signal, @export_marker)
end

Then('diagnostics should report the {word} error {string} without exposing the payload') do |signal, cause|
  message = "#{signal} export failed"
  records = local_diagnostics(@receipt_offset).select { |record| record['msg'] == message }
  diagnostic = a_hash_including(
    'level' => 'error', 'component' => "#{signal}s", 'error' => a_string_including(cause)
  )
  expect(records).to include(diagnostic)
  expect(File.read('reports/server.log', nil, @receipt_offset)).to exclude_telemetry_payload(@signal, @export_marker)
end

Then('local diagnostics should report {string} with {string}') do |message, cause|
  expect(@query_diagnostics).to include(a_hash_including('msg' => message, 'error' => cause))
end

Then('the first export should fail with status {string}') do |status|
  expect(@malformed_response).to be_a(GRPC::BadStatus)
  expect(@malformed_response.code).to eq(GRPC::Core::StatusCodes.const_get(status))
end

Then('the {word} export should fail with {string}') do |_signal, status|
  expect(@response).to be_a(GRPC::BadStatus)
  expect(@response.code).to eq(GRPC::Core::StatusCodes.const_get(status))
end
