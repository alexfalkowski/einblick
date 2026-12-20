# frozen_string_literal: true

Given('an uncatalogued service reports runtime, request and custom metrics') do
  publish_metric_query_fixture
end

Given('a busy and an idle instance report request durations using different histogram boundaries') do
  publish_metric_query_fixture('metric_fast_requests')
end

Given('cumulative counter samples on both sides of the retention cutoff') do
  publish_counter_at_retention_cutoff
end

Given('the reported {word} job durations have a gap within the first minute') do |temporality|
  publish_job_durations_with_gap(temporality)
end

When('I query the job rate and duration percentiles over three minutes') do
  query_job_durations
end

When('I query an hour of job rates ending {int} seconds past the minute') do |offset|
  finish = 180 + offset
  bounds = { 'start_time' => metric_time(finish - 3600), 'end_time' => metric_time(finish) }
  @job_rates = query_metric(observed_metric('job.duration'), 'RATE', bounds).time_series.first.buckets
end

When('I discover instruments across pages and query queue depth') do
  discover_metrics_by_page
  query_queue_depth
end

When('I query the cumulative and delta allocation rates') do
  query_allocations
end

When('I query the rate across the cutoff and again after the first retained sample') do
  query_rates_at_retention_cutoff
end

When('I query request rates and duration percentiles') do
  query_request_metrics
end

When('I request unsupported calculations and an expired metric range') do
  request_invalid_and_expired_metric_queries
end

When('I discover and query metrics with an expired query budget') do
  request_metrics_with_expired_budget
end

Then('both metric API requests should time out') do
  expect([@metric_discovery_timeout, @metric_query_timeout]).to all(have_attributes(code: 504))
end

Then('discovery should list the original instruments once') do
  expect(@metric_pages.map { |page| page.metrics.length }).to eq([1, 2, 2])
  expect(@metric_pages.last.next_page_token).to be_empty
  expect(@observed_metrics.map(&:name)).to match_array(
    %w[queue.depth go.memory.allocations go.memory.allocations http.server.request.duration rpc.server.call.duration]
  )
  expect(observed_metric('queue.depth')).to have_attributes(
    scope_name: 'example.jobs', scope_version: '1.0', unit: '{job}', kind: :METRIC_KIND_GAUGE
  )
end

Then('discovery should reject a damaged token and a token used with changed filters') do
  expect(@changed_metric_position.code).to eq(400)
  expect(@damaged_metric_token.code).to eq(400)
  expect(@reused_metric_token.code).to eq(400)
end

Then('the two queue series should carry their original instance and labels') do
  expect(@queue_pages.map { |page| page.time_series.length }).to eq([1, 1])
  expect(@queue_pages.last.next_page_token).to be_empty
  expect(@queue_pages.flat_map { |page| page.time_series.to_a }).to match_array(
    [have_metric_source('worker-a', 'imports'), have_metric_source('worker-b', 'imports')]
  )
  expect(@queue_worker.time_series.to_a).to match_array([have_metric_source('worker-a', 'imports')])
end

Then('the queue response should distinguish an exact integer, zero, a stale marker and a gap') do
  expect(queue_buckets('worker-a').first).to have_attributes(measurement: :int_value, int_value: 0, coverage: :COVERAGE_OBSERVED)
  expect(queue_buckets('worker-a')[3]).to have_attributes(measurement: :double_value, double_value: Float::INFINITY)
  expect(queue_buckets('worker-a')[4]).to have_attributes(measurement: :int_value, int_value: 9_007_199_254_740_993)
  expect(queue_buckets('worker-b')[1]).to have_attributes(measurement: nil, coverage: :COVERAGE_STALE)
  expect(queue_buckets('worker-b')[2]).to have_attributes(measurement: nil, coverage: :COVERAGE_NO_DATA)
end

Then('the combined queue series should report the observed total and partial coverage') do
  series = @queue_combined.time_series.first
  expect(series).to have_attributes(resource: nil, scope: nil)
  expect(series.attributes).to be_empty
  expect(series.buckets.first).to have_attributes(double_value: 8, coverage: :COVERAGE_OBSERVED)
  expect(series.buckets[1]).to have_attributes(double_value: 3, coverage: :COVERAGE_PARTIAL)
  expect(series.buckets[2]).to have_attributes(measurement: nil, coverage: :COVERAGE_NO_DATA)
  expect(series.buckets[3]).to have_attributes(double_value: Float::INFINITY, coverage: :COVERAGE_PARTIAL)
end

Then('the allocation series should show the exact rates and gaps') do
  expect(@cumulative_rate.unit).to eq('{allocation}/s')
  expect(@cumulative_rate.time_series.first.buckets).to have_metric_rates([nil, 2.0, 0.0, nil, 8.0])
  expect(@delta_rate.time_series.first.buckets).to have_metric_rates([nil, 3.0, nil, nil, nil])
end

Then('the allocation interval ending at the same time as another should have unavailable coverage') do
  bucket = @cumulative_rate.time_series.first.buckets[3]
  expect(bucket).to have_attributes(measurement: nil, coverage: :COVERAGE_UNAVAILABLE)
end

Then('the job rates should distinguish the partial minute, the observed minute and the empty minute') do
  expected = [
    have_attributes(double_value: 1, coverage: :COVERAGE_PARTIAL),
    have_attributes(double_value: 1, coverage: :COVERAGE_OBSERVED),
    have_attributes(measurement: nil, coverage: :COVERAGE_NO_DATA)
  ]
  expect(@job_rates.to_a).to match(expected)
end

Then('the job series should have {int} buckets with {int} seconds at each end') do |count, edge|
  widths = @job_rates.map { |bucket| bucket.end_time.seconds - bucket.start_time.seconds }
  expect(widths).to eq([edge] + Array.new(count - 2, 60) + [edge])
end

Then('the duration percentiles should reflect only the recorded jobs') do
  estimates = have_attributes(p50: 1, p95: be_within(0.0001).of(1.9), p99: be_within(0.0001).of(1.98))
  expected = [
    have_attributes(percentiles: estimates, coverage: :COVERAGE_PARTIAL),
    have_attributes(percentiles: estimates, coverage: :COVERAGE_OBSERVED),
    have_attributes(measurement: nil, coverage: :COVERAGE_NO_DATA)
  ]
  expect(@job_percentiles.to_a).to match(expected)
end

Then('the clipped range should show an unavailable rate followed by an observed rate') do
  cutoff = @clipped_rate.effective_start_time
  effective_start = Time.at(cutoff.seconds, cutoff.nanos, :nanosecond).utc
  expect(effective_start).to be_between(@retention_start, @retention_start + 30)
  buckets = @clipped_rate.time_series.first.buckets.reject { |bucket| bucket.coverage == :COVERAGE_NO_DATA }
  expected = [
    have_attributes(measurement: nil, coverage: :COVERAGE_UNAVAILABLE),
    have_attributes(double_value: 2, coverage: :COVERAGE_OBSERVED)
  ]
  expect(buckets).to match(expected)
end

Then('the later range should use the retained predecessor to show the same rate') do
  buckets = @lookback_rate.time_series.first.buckets.reject { |bucket| bucket.coverage == :COVERAGE_NO_DATA }
  expect(buckets).to match([have_attributes(double_value: 2, coverage: :COVERAGE_OBSERVED)])
end

Then('the HTTP request rates should retain their status labels') do
  expect(@http_rates.unit).to eq('1/s')
  expect(@http_rates.time_series.to_a).to match_array([have_http_metric_rate(200, 2), have_http_metric_rate(500, 2)])
end

Then('the cumulative gRPC request counts should yield four calls per second across both instances') do
  expect(@grpc_rate.unit).to eq('1/s')
  bucket = @grpc_rate.time_series.first.buckets[1]
  expect(bucket).to have_attributes(measurement: :double_value, double_value: 4, coverage: :COVERAGE_OBSERVED)
end

Then('both duration series should yield the combined percentiles in seconds') do
  [@http_duration, @grpc_duration].each do |response|
    expect(response.unit).to eq('s')
    bucket = response.time_series.first.buckets[1]
    expect(bucket.coverage).to eq(:COVERAGE_OBSERVED)
    expect(bucket.percentiles).to have_attributes(
      p50: be_within(0.0001).of(0.1), p95: be_within(0.0001).of(0.19), p99: be_within(0.0001).of(0.198)
    )
  end
end

Then('the incompatible histogram bucket should have unavailable coverage') do
  expect(@http_duration.time_series.first.buckets[3]).to have_attributes(coverage: :COVERAGE_UNAVAILABLE, measurement: nil)
end

Then('the API should return the observed rate and leave the first-bucket percentiles unavailable') do
  expect(@grpc_rate.time_series.first.buckets[1]).to have_attributes(coverage: :COVERAGE_OBSERVED, double_value: 2)
  [@http_duration, @grpc_duration].each do |response|
    expect(response.time_series.first.buckets[1]).to have_attributes(coverage: :COVERAGE_UNAVAILABLE, measurement: nil)
  end
end

Then('the API should reject the invalid calculations and report the expired range') do
  expect(@invalid_calc.code).to eq(400)
  expect(@unknown_calc.code).to eq(400)
  expect(@expired_query.code).to eq(410)
end

Then('the restored series should show twelve goroutines') do
  expect(@restored_goroutines.time_series.first.buckets.first).to have_attributes(int_value: 12, coverage: :COVERAGE_OBSERVED)
end

Given('a cumulative counter alternates between double and integer readings above double precision') do
  publish_mixed_counter
end

When('I query the rate of the mixed counter') do
  query_mixed_counter
end

Then('both one-count increases should contribute to the rate') do
  expect(@mixed_rates.to_a).to have_metric_rates([nil, 0.5, 1.0, nil, nil])
end

Given('one worker reports a wide histogram without a start time and another reports zero observations') do
  publish_delta_distributions
end

When('I query the worker percentiles, their combined percentiles and the busy worker rate') do
  query_delta_distributions
end

Then('the worker and combined median should agree inside the finite bucket') do
  [@distribution, @merged_distribution].each do |bucket|
    expect(bucket.coverage).to eq(:COVERAGE_OBSERVED)
    expect(bucket.percentiles.p50).to eq(5e307)
  end
  expect(@unknown_rate).to have_attributes(measurement: nil, coverage: :COVERAGE_UNAVAILABLE)
end
