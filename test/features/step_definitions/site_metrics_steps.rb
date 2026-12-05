# frozen_string_literal: true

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

Given('a worker reports filesystem capacity and usage') do
  publish_metric_query_fixture('metric_filesystems')
end

Given('the first instance reports only reserved space and overflow, and another reports mount capacity and usage') do
  publish_filesystems_with_incomplete_instance
end

Given('workers report filesystem metrics with pod and host names') do
  publish_named_filesystem_instances
end

When('I select {string} from the Filesystem legend on a {word}-range Metrics page') do |name, range|
  select_filesystem_instance(name, range)
end

Then('the legend should identify {string} as {string} and {string} as {string}') do |host, host_id, pod, pod_id|
  expect(@unfiltered_metrics).to identify_metric_instances(host => host_id, pod => pod_id)
end

Then('Metrics should show only {string} for the selected protocol and interval') do |instance|
  expect(@response).to show_metric_instance_selection(instance, @unfiltered_metrics)
end

When('I open Metrics with a result limit of {int}') do |limit|
  open_service_metrics('fixed', transports: [], max_results: limit)
end

When('I open Metrics for filesystem instance {string} with a result limit of {int}') do |instance, limit|
  open_service_metrics('fixed', filters: { 'instance' => instance }, transports: [], max_results: limit)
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

Then('the runtime charts should show instance readings only when inspecting a bucket') do
  expect(@response).to show_allocation_coverage
end

Then('the allocation chart should show the small increases and the measured zero') do
  expect(@response).to show_precise_allocation_rates
end

Then('the shortened legend label should reveal the full instance ID {string}') do |instance|
  expect(@response).to identify_shortened_metric_instance(instance)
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

Then('Filesystem should report omitted mounts') do
  expect(@response).to report_omitted_filesystem_mounts
end

Then('the client panels should show these readings') do |table|
  table.hashes.each { |readings| expect(@response).to show_client_metric_readings(readings) }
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
