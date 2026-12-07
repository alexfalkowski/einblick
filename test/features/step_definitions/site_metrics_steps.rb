# frozen_string_literal: true

Given('runtime metrics have been reported by {string}') do |services|
  publish_catalog_runtime_metrics(services)
end

Given('it reports a measured zero followed by a stale goroutine sample') do
  publish_metrics_goroutines
end

Given('a service reports SQL and Redis client metrics') do
  publish_client_readings
end

Given('a worker reports outbound HTTP and gRPC metrics') do
  publish_metric_query_fixture('metric_outbound')
end

Given('a service reports large allocation counts as integers and doubles') do
  publish_metric_query_fixture('metric_runtime_precision')
end

Given('two workers report Go runtime levels and allocation rates') do
  publish_runtime_overview
end

Given('two hosts report runtime levels without instance IDs') do
  publish_anonymous_runtime
end

Given('a worker reports an allocation at the last OTLP timestamp') do
  publish_last_timestamp_allocation
end

Given('a worker reports filesystem capacity and usage') do
  publish_metric_query_fixture('metric_filesystems')
end

Given('the first instance reports only reserved space and overflow, and another reports mount capacity and usage') do
  publish_filesystems_with_incomplete_instance
end

Given('workers report metrics now and at an earlier time') do
  publish_runtime_instances_at_different_times
end

Given('two pods report the same persistent mount before and after a rollout handoff') do
  publish_metric_query_fixture('metric_filesystems')
end

Given('two hosts without instance IDs report the same mount and device name during a handoff') do
  publish_anonymous_filesystems
end

Given('a worker reported allocations a few minutes ago') do
  publish_metric_query_fixture('metric_runtime_precision', seconds_ago: 130)
end

When('I select and clear the suggestion for {string} on a {word}-range Metrics page') do |id, range|
  select_and_clear_metric_instance(id, range)
end

Then('the suggestions should show the instances that reported in the {word} range') do |range|
  expect(@unfiltered_metrics).to suggest_reporting_instances(range)
  expect(@instance_metrics).to suggest_reporting_instances(range)
end

Then('selecting the suggestion should filter Metrics to {string} for the selected protocol and interval') do |instance|
  expect(@instance_metrics).to show_metric_instance_selection(instance, @unfiltered_metrics)
end

Then('clearing the instance should restore the service overview for the same selection') do
  expect(@response).to show_cleared_metric_instance(@unfiltered_metrics)
end

Then('one bucket should show {int}, {int} and {int} allocations per second across those selections') do |before, selected, after|
  bucket = metric_time(2)
  expect(@unfiltered_metrics).to show_runtime_reading('allocations', bucket, "#{before} alloc/s")
  expect(@instance_metrics).to show_runtime_reading('allocations', bucket, "#{selected} alloc/s")
  expect(@response).to show_runtime_reading('allocations', bucket, "#{after} alloc/s")
end

Then('the goroutine overview should show the busiest host and offer no instance IDs') do
  expect(@response).to show_runtime_reading('goroutines', metric_time(2), '12 goroutines')
  expect(@response).to suggest_instances([])
end

When('I open Metrics with a result limit of {int}') do |limit|
  open_service_metrics('fixed', transports: [], max_results: limit)
end

When('I open Metrics for filesystem instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance }, transports: [])
end

When('I open HTTP-filtered Metrics for worker instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance, 'protocol' => 'http' }, transports: [])
end

When('I open Metrics for the configured services') do
  open_catalog_metrics
end

When('I open a {word} link for {string} with protocol {string}') do |view, service, protocol|
  open_protocol_view(view.downcase, service, protocol)
end

Then('the dashboard should offer runtime context without a server panel') do
  expect(@response).to show_metrics_protocols
end

Then('the investigation link should report an invalid request') do
  expect(@response.code).to eq(400)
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

When('I open Metrics for the interval with only a SQL pool reading') do
  open_service_metrics('fixed', filters: { 'start_time' => metric_time(0), 'end_time' => metric_time(1) })
end

When("I view the worker's last 15 minutes of Metrics") do
  open_service_metrics('rolling', filters: { 'window' => '15m' }, transports: [])
end

When('I open its Metrics page for instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance })
end

When('I open its Metrics page with catalog resource attribute service.instance.id set to {string}') do |instance|
  open_service_metrics('fixed', instance)
end

Then('Metrics should show pooled duration, traffic, error percentages and failure volume in their display units') do
  expect(@response).to show_request_metrics
end

Then('the goroutine chart should show zero and stale as distinct states') do
  expect(@response).to show_metrics_goroutine_coverage
end

Then('the charts should leave gaps unlabeled and identify empty buckets on inspection') do
  expect(@response).to show_inspectable_metric_gaps
end

When('I view its Metrics before the first reading') do
  open_service_metrics('fixed', filters: { 'start_time' => metric_time(-60), 'end_time' => metric_time(-30) })
end

Then('I should see one empty result beneath the Metrics filters') do
  expect(@response).to show_empty_metrics_selection
end

Then('Metrics should show the rates for only the selected resource') do
  expect(@response).to show_resource_request_metrics
end

Then('the allocation chart should show readings and gaps when inspecting a bucket') do
  expect(@response).to show_allocation_coverage
end

Then('the chart tooltips should explain the readings by instance') do
  expect(@response).to explain_runtime_readings(:instance)
end

Then('the chart tooltips should explain the service overview') do
  expect(@response).to explain_runtime_readings(:overview)
end

Then('the Go runtime overview should show the largest levels and the total allocation rate with its coverage') do
  expect(@response).to show_runtime_overview
  expect(@response).to show_runtime_reading('memory', metric_time(3), '300 MiB · Partial coverage')
end

Then('the allocation chart should show the small increases and the measured zero') do
  expect(@response).to show_precise_allocation_rates
end

Then('the instance suggestions should include the full ID {string}') do |instance|
  expect(@response).to suggest_exact_metric_instance(instance)
end

Then('Filesystem should identify the mounts and show these bucket readings') do |table|
  expect(@response).to show_filesystem_metrics(table.hashes)
end

Then('a used-space sample without available space should leave utilization unavailable') do
  expect(@response).to show_unavailable_filesystem_utilization
end

Then('Filesystem should show only the mounts for {string}') do |instance|
  expect(@response).to show_filesystem_instance(instance)
end

Then('Filesystem should show {string} with {string} total capacity') do |legend, capacity|
  expect(@response).to show_only_filesystem_mount(legend, capacity)
end

Then('Filesystem should show one series for {string} across the rollout') do |mount|
  expect(@response).to show_filesystem_rollout(mount, metric_time(3))
end

Then('the client panels should show these readings') do |table|
  table.hashes.each { |readings| expect(@response).to show_client_metric_readings(readings) }
end

Then('SQL should show four empty request charts and a pool reading of {int} connections') do |connections|
  expect(@response).to show_sql_pool_without_operations(connections)
end

Then('Outbound should show four charts for each client with these readings') do |table|
  expect(@response).to show_outbound_request_metrics(table.hashes)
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

Then('idle request charts should show zero traffic and failures with no failure percentage') do
  expect(@response).to show_idle_request_metrics
end

Given('a service reports SQL operations with overflowed attributes') do
  publish_client_readings(end_second: 5)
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

Given('a service reports correlated telemetry and requests from other sources') do
  prepare_linked_requests
end

When('I investigate a gRPC chart bucket for the instance selected by the instance field') do
  follow_metric_investigation(instance: 'worker-a')
end

When('I investigate a gRPC chart bucket for the instance selected by the service catalog') do
  follow_metric_investigation(resource_instance: 'worker-a')
end

Then('the linked views should keep the service, protocol, instance and exact bucket') do
  expect(@linked_bucket).to show_investigation_selection(@linked_selection.except('instance'))
  [@bucket_logs, @bucket_traces, @bucket_waterfall, @bucket_related_logs, @bucket_metrics].each do |page|
    expect(page).to show_investigation_selection(@linked_selection)
  end
  expect(@bucket_logs).to show_investigation_logs('selected gRPC request')
  expect(@bucket_related_logs).to show_investigation_logs('selected gRPC request')
  expect(@bucket_traces).to show_investigation_roots('worker-a grpc root')
  expect(@bucket_metrics).to show_investigation_metrics('gRPC server')
end

Then('the waterfall should include the downstream span') do
  expect(@bucket_waterfall).to show_trace_spans(@linked_spans)
end

Then("all protocols should include the instance's unclassified log") do
  expect(@all_protocol_logs).to show_investigation_logs('selected gRPC request', 'unclassified worker log', 'HTTP request')
end
