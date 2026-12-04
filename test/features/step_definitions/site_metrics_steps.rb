# frozen_string_literal: true

Given('it reports a measured zero followed by a stale goroutine sample') do
  publish_metrics_goroutines
end

Given('a service reports SQL and Redis client metrics') do
  publish_client_readings
end

When('I open Metrics for the configured services') do
  open_catalog_metrics
end

Then('each service should show the configured server panels and runtime context') do
  expect(@catalog_metrics.fetch('web')).to show_metrics_protocols('HTTP server')
  expect(@catalog_metrics.fetch('grpc-only')).to show_metrics_protocols('gRPC server')
  expect(@catalog_metrics.fetch('bezeichner')).to show_metrics_protocols('HTTP server', 'gRPC server')
  expect(@catalog_metrics.fetch('worker')).to show_metrics_protocols
end

Then('the service picker should follow configuration order and select the first service by default') do
  expect(@default_metrics).to offer_metric_services(%w[grpc-only worker abgleich bezeichner einblick standort web])
end

When('I open its {word}-range Metrics page') do |range|
  open_service_metrics(range)
end

When('I open its Metrics page with catalog resource attribute service.instance.id set to {string}') do |instance|
  open_service_metrics('fixed', instance)
end

Then('Metrics should show pooled latency, traffic and non-success rates in their display units') do
  expect(@response).to show_request_metrics
end

Then('the goroutine chart should show zero and stale as distinct states') do
  expect(@response).to show_metrics_goroutine_coverage
end

Then('Metrics should show the rates for only the selected resource') do
  expect(@response).to show_resource_request_metrics
end

Then('each worker should have a current reading and their unusable allocation bucket should be marked unavailable') do
  expect(@response).to show_allocation_coverage
end

Then('the client panels should show these readings') do |table|
  table.hashes.each { |readings| expect(@response).to show_client_metric_readings(readings) }
end

Then('each chart should use at most 60 buckets for the long range') do
  expect(@response).to show_bounded_metrics_charts
end

When('I open the {string} Metrics with browser languages {string}') do |layout, languages|
  open_localized_metrics(layout, languages)
end

Then('the Metrics {string} should render in {string} with matching language metadata') do |layout, language|
  expect(@response).to show_localized_metrics(layout, language)
end

When('the Metrics refresh exceeds the local query deadline') do
  request_metrics_past_query_deadline
end

Then('the refresh should report the timeout in Spanish') do
  expect(@response).to show_metrics_timeout
end

When('I start Einblick with service catalog entries {string}') do |entries|
  attempt_catalog_start(entries)
end

Then('startup should fail with the catalog error {string}') do |diagnostic|
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include(diagnostic)
end

Then('HTTP and gRPC should show latency estimates within the first 5 ms bucket') do
  %w[http grpc].each do |protocol|
    expect(MetricsView.bucket_labels(@response, protocol, 'latency'))
      .to include(a_string_including('p50 2.5 ms', 'p95 4.75 ms', 'p99 4.95 ms'))
  end
end

Given('a service reports SQL operations with overflowed attributes') do
  publish_metric_query_fixture('metric_clients')
end

Then('SQL traffic and latency should include overflow while error coverage distinguishes unknown and partial outcomes') do
  expect(@response).to show_sql_overflow_coverage
end

When('I open an observed runtime bucket for instance {string}') do |instance|
  open_worker_bucket(instance)
end

Then('the selected interval and instance should carry through to its readings') do
  expect(@response).to show_selected_metric_bucket(@instance_metrics)
end
