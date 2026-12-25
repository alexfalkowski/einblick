# frozen_string_literal: true

Given('runtime metrics have been reported by {string}') do |services|
  publish_catalog_runtime_metrics(services)
end

Given('the dashboard service reports runtime, request and custom metrics') do
  publish_metric_query_fixture
end

Given('a worker first reports HTTP 500 in a later {word} histogram but has reported gRPC failures before the range') do |temporality|
  publish_late_http_failures(temporality)
end

Given('a worker reports HTTP 200 and 500 counts, then only an unchanged HTTP 200 count') do
  publish_incomplete_http_report
end

Given('an idle worker changes its gRPC duration histogram boundaries') do
  publish_idle_requests_with_changed_bounds
end

Given('the service replaces its workers while serving requests and calling dependencies') do
  publish_worker_replacement
end

Given('replacement workers reuse the original instance IDs in a new service namespace') do
  publish_worker_replacement(namespace: 'west')
end

Given('the service replaces workers that reported without instance IDs') do
  publish_anonymous_worker_replacement
end

Given('the dashboard service reports metrics across the retention cutoff') do
  publish_metrics_near_retention
end

Given('these deployments occurred around the Metrics range:') do |deployments|
  publish_metric_deployments(deployments.hashes)
end

When('I open and narrow Metrics for worker instance {string} with a result limit of {int}') do |instance, limit|
  open_and_narrow_metric_deployments(instance, limit)
end

Then('the HTML charts should expose the deployments and keep their bucket actions') do
  overlap = (@deployment_anchor + Rational('2.000000001')).iso8601(9)
  deployments = [
    ['Deployed', @deployment_anchor.iso8601, timeline_environment('staging'), '1.0.0'],
    ['Upgraded', (@deployment_anchor + Rational('1.95')).iso8601(2), timeline_environment('production'), '1.1.0'],
    ['Upgraded', overlap, timeline_environment('production'), '2.0.0'],
    ['Rolled back', overlap, timeline_environment('production'), '1.0.1'],
    ['Upgraded', (@deployment_anchor + Rational('2.05')).iso8601(2), timeline_environment('production'), '1.0.2']
  ]
  expect(@metric_deployments).to show_metric_deployments(@metric_service, deployments)
  expect(@metric_deployment_bucket).to show_selected_metric_bucket(@metric_deployments)
end

Then('the refreshed charts should show only the overlapping deployments') do
  overlap = (@deployment_anchor + Rational('2.000000001')).iso8601(9)
  deployments = [
    ['Upgraded', overlap, timeline_environment('production'), '2.0.0'],
    ['Rolled back', overlap, timeline_environment('production'), '1.0.1']
  ]
  expect(@narrowed_metric_deployments).to show_metric_deployments(@metric_service, deployments)
end

Then('the partial Metrics charts should show only the retained deployment') do
  expect(@response).to report_partial_range(true)
  deployments = [['Upgraded', (@deployment_anchor + 600).iso8601, timeline_environment('production'), '2.0.0']]
  expect(@response).to show_metric_deployments(@metric_service, deployments)
end

Given('it reports a measured zero followed by a stale goroutine sample') do
  publish_metrics_goroutines
end

Given('a service reports SQL and Redis client metrics') do
  publish_client_readings
end

Given('a worker sends SQL and Redis pool collections as {string} with stale readings from one SQL pool') do |layout|
  publish_pool_collections(layout)
end

Given('a worker sends pool collections with {word} missing its {string}') do |pool, readings|
  publish_pool_collections_with_missing_waits(pool, readings)
end

Given('a SQL pool sends a common wait snapshot then a count at {int} ms and a duration at 2000 ms in one request') do |count_ms|
  publish_unmatched_pool_waits(count_ms)
end

Given('a Redis pool reports an incomplete connection snapshot and a second pool reports only timeouts') do
  publish_metric_query_fixture('metric_redis_pool_snapshots')
end

Given('two SQL pools report completed waits and only one reports its next collection') do
  publish_metric_query_fixture('metric_pool_coverage')
end

Given('named pools report connections, waits and timeouts alongside SDK overflow') do
  publish_pool_overflow
end

Given('a worker reports outbound HTTP and gRPC metrics') do
  publish_metric_query_fixture('metric_outbound')
end

Given('a service reports large allocation counts as integers and doubles') do
  publish_metric_query_fixture('metric_runtime_precision')
end

Given('an instance reports allocation rates from a small fraction to a very large finite rate') do
  publish_metric_query_fixture('metric_allocation_rates')
end

Given('two workers report Go runtime metrics and filesystem readings') do
  publish_system_overview
end

Given('two workers report delta and cumulative host counters and cumulative GC pauses') do
  publish_metric_query_fixture('metric_system')
end

Given('two hosts report runtime levels without instance IDs') do
  publish_anonymous_runtime
end

Given('two service namespaces report 6 and 12 goroutines under the same instance ID') do
  publish_namespaced_runtime
end

Given('a worker reports an allocation at the last OTLP timestamp') do
  publish_last_timestamp_allocation
end

Given('a worker reports filesystem capacity and usage') do
  publish_metric_query_fixture('metric_filesystems')
end

Given('a worker reports only used and free space for its work mount') do
  publish_metric_query_fixture('metric_usage_only', service: 'fixture-service')
end

Given('workers report filesystem resizes and a mount handoff as {string}') do |layout|
  publish_filesystem_collections(layout)
end

Given('a worker has sent usage for a resized mount and its limit request is pending') do
  publish_filesystem_with_pending_limit
end

When('the delayed filesystem limit arrives') do
  publish_delayed_filesystem_limit
end

When('the worker sends the next complete filesystem collection') do
  publish_recovered_filesystem_collection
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
  publish_metric_query_fixture('metric_runtime_precision', seconds_ago: 360)
end

Given('a worker reported allocations every two minutes and missed its fourth export') do
  publish_periodic_allocations
end

Given('a service reports SQL operations with overflowed attributes') do
  publish_client_readings(end_second: 5)
end

Given('request histograms started before retention without a retained predecessor') do
  publish_requests_started_before_retention
end

Given('a gRPC histogram reports more calls but fewer in its fastest bucket than its retained predecessor') do
  publish_requests_with_decreasing_bucket
end

When('I select and clear the suggestion for {string} on a {word}-range Metrics page') do |id, range|
  select_and_clear_metric_instance(id, range)
end

When('I open Metrics with a result limit of {int}') do |limit|
  open_metrics_with_result_limit(limit)
end

When('I open Metrics from second {int} to second {int} of the reported readings') do |first, last|
  open_service_metrics('fixed', filters: { 'start_time' => metric_time(first), 'end_time' => metric_time(last) })
end

When('I open a Metrics link from {int} days ago to {int} days ago') do |start_days, end_days|
  open_metrics_range_link(start_days, end_days)
end

When('I open Metrics for filesystem instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance })
end

When('I open HTTP-filtered Metrics for worker instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance, 'protocol' => 'http' })
end

When('I open Metrics for the configured services') do
  open_catalog_metrics
end

When('I open a {word} link for {string} with protocol {string}') do |view, service, protocol|
  open_protocol_view(view.downcase, service, protocol)
end

When('I open its {word}-range Metrics page') do |range|
  open_service_metrics(range)
end

When('I open its fixed-range Metrics page in {string}') do |language|
  open_service_metrics('fixed', language: language)
end

When('I open Metrics for the interval with only a SQL pool reading') do
  open_service_metrics('fixed', filters: { 'start_time' => metric_time(0), 'end_time' => metric_time(1) })
end

When("I view the worker's Metrics with the {string} preset") do |preset|
  open_service_metrics('rolling', filters: { 'window' => preset })
end

When('I open its Metrics page for instance {string}') do |instance|
  open_service_metrics('fixed', filters: { 'instance' => instance })
end

When('I narrow the HTTP request rate for instance {string} to second {int}') do |instance, second|
  select_request_bucket('http', second, instance)
end

When('I view its Metrics before the first reading') do
  open_service_metrics('fixed', filters: { 'start_time' => metric_time(-60), 'end_time' => metric_time(-30) })
end

When('I open the {string} Metrics with browser languages {string}') do |layout, languages|
  open_localized_metrics(layout, languages)
end

When('the Metrics query exceeds the local query deadline') do
  request_metrics_past_query_deadline
end

When('I start Einblick with service catalog entries {string}') do |entries|
  attempt_catalog_start(entries)
end

When('I open an observed runtime bucket for instance {string}') do |instance|
  open_worker_bucket(instance)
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

Then('one bucket should show {int}, {int} and {int} allocations per minute across those selections') do |before, selected, after|
  bucket = metric_time(2)
  expect(@unfiltered_metrics).to show_runtime_reading('allocations', bucket, "#{before} alloc/min")
  expect(@instance_metrics).to show_runtime_reading('allocations', bucket, "#{selected} alloc/min")
  expect(@response).to show_runtime_reading('allocations', bucket, "#{after} alloc/min")
end

Then('the goroutine overview should show the busiest host and offer no instance IDs') do
  expect(@response).to show_runtime_reading('goroutines', metric_time(2), '12 goroutines')
  expect(@response).to suggest_instances([])
end

Then('the runtime charts should show {int} goroutines and {int} allocations per minute') do |count, rate|
  expect(@response).to show_runtime_reading('goroutines', metric_time(2), "#{count} goroutines")
  expect(@response).to show_runtime_reading('allocations', metric_time(2), "#{rate} alloc/min")
end

Then('the dashboard should offer runtime context without a server panel') do
  expect(@response).to show_metrics_protocols
end

Then('the investigation link should report an invalid request') do
  expect(@response.code).to eq(400)
end

Then('the Metrics page should show {string} with HTTP {int}') do |message, status|
  expect(@response.code).to eq(status)
  expect(Nokogiri::HTML5(@response.body).at_css('#results [role=alert]').text).to eq(message)
end

Then('each service should show the configured server panels and runtime context') do
  expect(@catalog_metrics.fetch('web')).to show_metrics_protocols('HTTP server')
  expect(@catalog_metrics.fetch('grpc-only')).to show_metrics_protocols('gRPC server')
  expect(@catalog_metrics.fetch('bezeichner')).to show_metrics_protocols('HTTP server', 'gRPC server')
  expect(@catalog_metrics.fetch('worker')).to show_metrics_protocols
end

Then('switching from {string} to {string} should change the hourly chart buckets from {int} to {int} seconds') do |from, to, before, after|
  expect(@catalog_metrics.fetch(from)).to show_metric_intervals(60, before)
  expect(@catalog_metrics.fetch(to)).to show_metric_intervals(60, after)
end

Then('the service picker should follow configuration order and select the first service by default') do
  expect(@default_metrics).to offer_metric_services(%w[grpc-only worker abgleich bezeichner einblick standort web])
end

Then('Metrics should show pooled duration, traffic and failure volume in their display units') do
  expect(@response).to show_request_metrics(metric_time(2))
end

Then('HTTP should show complete readings before the first failure and include it afterwards') do
  panel = Nokogiri::HTML5(@response.body).at_css('[data-protocol="http"]')
  expect(MetricsView.bucket_at(panel, 'traffic', metric_time(2))['aria-label']).to end_with(' · 120 req/min')
  expect(MetricsView.bucket_at(panel, 'latency', metric_time(2))['aria-label']).to end_with(' · p99 196 ms')
  expect(MetricsView.bucket_at(panel, 'non_success', metric_time(2))['aria-label']).to end_with(' · HTTP 5xx 0 req/min')
  expect(MetricsView.bucket_at(panel, 'error_share', metric_time(2))['aria-label']).to end_with(' · HTTP 5xx 0 %')
  expect(MetricsView.bucket_at(panel, 'error_share', metric_time(4))['aria-label']).to end_with(' · HTTP 5xx 33.33 %')
end

Then('missing readings from established HTTP and gRPC series should leave gaps in Error share') do
  document = Nokogiri::HTML5(@response.body)
  { 'http' => 5, 'grpc' => 2 }.each do |protocol, second|
    panel = document.at_css("[data-protocol='#{protocol}']")
    bucket = MetricsView.bucket_at(panel, 'error_share', metric_time(second))
    expect(bucket['aria-label'].split(' · ').drop(1)).to eq(['Partial coverage'])
  end
end

Then('Error share should show these readings before and after the replacement') do |table|
  panels = Nokogiri::HTML5(@response.body).css('.metrics-panel').to_h { |panel| [panel.at_css('h3').text, panel] }
  table.hashes.each do |row|
    panel = panels.fetch(row.fetch('panel'))
    readings = [2, 6].map do |second|
      bucket = MetricsView.bucket_at(panel, 'error_share', metric_time(second))
      bucket['aria-label'].split(' · ').drop(1).join(' · ')
    end
    expect(readings).to eq(row.values_at('before', 'after'))
  end
end

Then('the goroutine chart should show zero and stale as distinct states') do
  expect(@response).to show_metrics_goroutine_coverage
end

Then('the charts should leave gaps unlabeled and identify empty buckets on inspection') do
  expect(@response).to show_inspectable_metric_gaps
end

Then('the allocation chart should show two consecutive rates, a gap and another rate') do
  expect(@response).to show_allocation_rates_with_gap
end

Then('I should see one empty result beneath the Metrics filters') do
  expect(@response).to show_empty_metrics_selection
end

Then('Metrics should show the rates for only the selected instance') do
  expect(@response).to show_instance_request_metrics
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

Then('the allocation chart should label the plotted rates as {string}, {string}, {string} and {string}') do |*labels|
  expect(@response).to show_localized_allocation_rates(labels)
end

Then('the instance suggestions should include the full ID {string}') do |instance|
  expect(@response).to suggest_exact_metric_instance(instance)
end

Then('Filesystem should identify the mounts and show these bucket readings') do |table|
  expect(@response).to show_filesystem_metrics(table.hashes)
end

Then('the used-only sample for {string} at second {int} should leave utilization unavailable') do |mount, second|
  expect(@response).to show_unavailable_filesystem_utilization(mount, metric_time(second))
end

Then('Filesystem should show only the mounts for {string}') do |instance|
  expect(@response).to show_filesystem_instance(instance)
end

Then('Filesystem should show {string} with {string} total capacity') do |legend, capacity|
  expect(@response).to show_only_filesystem_mount(legend, 'filesystem_capacity', capacity)
end

Then('Filesystem should show {string} with {string} available space') do |legend, available|
  expect(@response).to show_only_filesystem_mount(legend, 'filesystem_available', available)
end

Then('the space consumption chart for {string} should show these readings') do |mount, table|
  table.hashes.each do |row|
    expect(@response).to show_mount_reading('filesystem_consumption', mount, metric_time(row.fetch('second').to_i), row.fetch('MiB/min'))
  end
end

Then('the available space for {string} at second {int} should be {int} GiB') do |mount, second, available|
  expect(@response).to show_mount_reading('filesystem_available', mount, metric_time(second), available.to_s)
end

Then('Filesystem should show one series for {string} across the rollout') do |mount|
  expect(@response).to show_filesystem_rollout(mount, metric_time(3))
end

Then('the Host charts should show these bucket readings') do |table|
  table.hashes.each do |row|
    expect(@response).to show_host_readings(metric_time(row.fetch('second').to_i), row)
  end
end

Then('the GC pause chart should show these bucket readings') do |table|
  table.hashes.each do |row|
    expect(@response).to show_runtime_reading('gc_pause', metric_time(row.fetch('second').to_i), row.fetch('p95'))
  end
end

Then('the client panels should show these readings') do |table|
  table.hashes.each { |readings| expect(@response).to show_client_metric_readings(readings) }
end

Then('the pool panels should show these readings') do |table|
  table.hashes.each { |readings| expect(@response).to show_pool_metric_readings(readings) }
end

Then('the pool charts should show these bucket readings') do |table|
  table.hashes.each do |row|
    start = metric_time(row.fetch('second').to_i)
    expect(@response).to show_pool_bucket(row.fetch('client'), row.fetch('chart'), start, row.fetch('reading'))
  end
end

Then('SQL should show four empty request charts and a pool reading of {int} connections') do |connections|
  expect(@response).to show_sql_pool_without_operations(connections)
end

Then('Outbound should show four charts for each client with these readings') do |table|
  expect(@response).to show_outbound_request_metrics(table.hashes)
end

Then('every chart should cover {int} minutes in {int}-second buckets clipped to the selected range') do |minutes, seconds|
  expect(@response).to show_metric_intervals(minutes, seconds)
end

Then('each chart should use at most 60 buckets for the long range') do
  expect(@response).to show_bounded_metrics_charts
end

Then('the Metrics {string} should render in {string} with matching language metadata') do |layout, language|
  expect(@response).to show_localized_metrics(layout, language)
end

Then('the full Metrics page should show the timeout in Spanish') do
  expect(@metrics_page).to show_browser_timeout('/metrics', 'full')
end

Then('the in-page Metrics query should show the timeout in Spanish') do
  expect(@response).to show_browser_timeout('/metrics', 'partial')
end

Then('the Metrics failure log should identify the timed-out query') do
  expect(@metrics_failure).to include(
    'component' => 'metrics',
    'error' => 'context deadline exceeded',
    'queried_service' => 'web',
    'query_range' => '1h0m0s',
    'duration' => match(/\A\d.*s\z/)
  )
end

Then('startup should fail with the catalog error {string}') do |diagnostic|
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include(diagnostic)
end

Then('HTTP and gRPC should show 120 observed calls per minute and latency within the first 5 ms bucket') do
  %w[http grpc].each do |protocol|
    unit = protocol == 'http' ? 'req/min' : 'calls/min'
    rate = MetricsView.chart(@response, protocol, 'traffic')
    expect(rate['data-display-factor']).to eq('60')
    bucket = rate.at_css('.metrics-bucket:not([data-note]):has([data-value="2"])')
    expect(bucket).not_to be_nil
    expect(bucket['aria-label']).to end_with(" · 120 #{unit}")
    expect(MetricsView.bucket_labels(@response, protocol, 'latency'))
      .to include(a_string_including('p50 2.5 ms', 'p95 4.75 ms', 'p99 4.95 ms'))
  end
end

Then('gRPC should show unavailable error share and failed calls when no status was reported') do
  panel = Nokogiri::HTML5(@response.body).at_css('[data-protocol="grpc"]')
  expect(MetricsView.bucket_at(panel, 'error_share', metric_time(2))['aria-label']).to end_with(' · Value unavailable')
  expect(MetricsView.bucket_at(panel, 'non_success', metric_time(2))['aria-label']).to end_with(' · Value unavailable')
end

Then('idle request charts should show zero traffic and failures, an error share baseline and a duration gap') do
  expect(@response).to show_idle_request_metrics
end

Then('the zero HTTP rate should show partial coverage before and after narrowing') do
  start = @linked_selection.fetch('start_time')
  expect(MetricsView.bucket_labels(@response, 'http', 'traffic').size).to eq(1)
  [@instance_metrics, @response].each do |page|
    panel = Nokogiri::HTML5(page.body).at_css('[data-protocol="http"]')
    expect(MetricsView.bucket_at(panel, 'traffic', start)['aria-label']).to end_with(' · 0 req/min · Partial coverage')
    share = MetricsView.bucket_at(panel, 'error_share', start)
    expect(share['data-note']).to eq('Partial coverage')
    expect(share.css('span[data-value]').map { |value| value['data-value'] }).to eq(['', ''])
    expect(MetricsView.bucket_at(panel, 'latency', start)['data-note']).to eq('No samples')
  end
end

Then('the selected HTTP bucket should show {string} for Error share') do |reading|
  expect(MetricsView.bucket_labels(@response, 'http', 'error_share')).to contain_exactly(a_string_ending_with(" · #{reading}"))
end

Then('the idle HTTP rate should show zero in all three reporting buckets') do
  panel = Nokogiri::HTML5(@response.body).at_css('[data-protocol="http"]')
  (2..4).each do |second|
    bucket = MetricsView.bucket_at(panel, 'traffic', metric_time(second))
    expect(bucket['aria-label']).to end_with(' · 0 req/min')
  end
end

Then('the request charts should show gaps after the last report') do
  panels = Nokogiri::HTML5(@response.body).css('.metrics-panel[data-protocol]')
  expect(panels.map { |panel| panel['data-protocol'] }).to eq(%w[http grpc])
  panels.each do |panel|
    %w[traffic error_share latency non_success].each do |chart|
      gap = MetricsView.bucket_at(panel, chart, metric_time(5))
      expect(gap['data-note']).to eq('No samples')
      expect(gap.css('span[data-value]').map { |reading| reading['data-value'] }).to all(eq(''))
    end
  end
end

Then('gRPC should show the usable interval with partial rate and latency coverage') do
  expect(MetricsView.bucket_labels(@response, 'grpc', 'traffic'))
    .to include(a_string_including('480 calls/min · Partial coverage'))
  expect(MetricsView.bucket_labels(@response, 'grpc', 'latency'))
    .to include(a_string_including('p50 2.5 ms', 'p95 4.75 ms', 'p99 4.95 ms', 'Partial coverage'))
end

Then('the affected gRPC bucket should show 30 calls per minute and unavailable latency') do
  expect(@response.code).to eq(200)
  panel = Nokogiri::HTML5(@response.body).at_css('[data-protocol="grpc"]')
  expect(MetricsView.bucket_at(panel, 'traffic', metric_time(2))['aria-label']).to end_with(' · 30 calls/min')
  expect(MetricsView.bucket_at(panel, 'latency', metric_time(2))['aria-label']).to end_with(' · Value unavailable')
end

Then('SQL traffic and latency should include overflow while error coverage distinguishes unknown and partial outcomes') do
  expect(@response).to show_sql_overflow_coverage
end

Then('the selected interval and instance should carry through to its readings') do
  expect(@response).to show_selected_metric_bucket(@instance_metrics)
end
