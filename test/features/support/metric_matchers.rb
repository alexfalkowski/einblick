# frozen_string_literal: true

# Decodes the persisted metric context and point for typed comparisons.
module MetricStorageExpectations
  def resource_rows(resource)
    header = resource.class.new(resource: resource.resource, schema_url: resource.schema_url)
    resource.scope_metrics.flat_map do |scope|
      scope_header = scope.class.new(scope: scope.scope, schema_url: scope.schema_url)
      scope.metrics.flat_map { |metric| metric_rows(metric).map { |point| [header, scope_header, *point] } }
    end
  end

  def metric_rows(metric)
    return [] unless %i[gauge sum histogram].include?(metric.data)

    points = metric.public_send(metric.data).data_points.reject { |point| point.time_unix_nano.zero? }
    descriptor = metric_descriptor(metric)
    points.map { |point| [descriptor, *point_values(point, metric.data)] }
  end

  def metric_descriptor(metric)
    descriptor = Google::Protobuf.deep_copy(metric)
    descriptor.public_send(metric.data).data_points.clear
    descriptor
  end

  def point_values(point, kind)
    normalized = Google::Protobuf.deep_copy(point)
    normalized.attributes.replace(normalized.attributes.sort_by(&:key))
    start = kind == :gauge ? 0 : point.start_time_unix_nano
    [normalized, start, point.time_unix_nano]
  end
end

RSpec::Matchers.define :have_stored_metric_points do |request, started, inspected|
  include MetricStorageExpectations

  match do |rows|
    @expected = request.resource_metrics.flat_map { |resource| resource_rows(resource) }
    @actual = rows.zip(@expected).map do |row, expected|
      next row unless expected

      messages = row.take(4).zip(expected.take(4)).map { |json, message| message.class.decode_json(json) }
      messages + row[4, 2]
    end
    @actual == @expected && rows.all? { |row| (started..inspected).cover?(row.last) }
  end

  failure_message do
    "expected the metric headers, typed points and exact timestamps to match. Expected #{@expected.inspect}, got #{@actual.inspect}"
  end
end

RSpec::Matchers.define :have_committed_metric_export do |requests, initial, retries, started, inspected|
  match do |rows|
    accepted = be_a(Einblick::OTLP.response_type('metrics')).and have_attributes(partial_success: nil)
    conflict = have_attributes(partial_success: have_attributes(rejected_data_points: 1))
    retryable = be_a(GRPC::BadStatus).and have_attributes(code: GRPC::Core::StatusCodes::UNAVAILABLE)

    requests.each_index.any? do |winner|
      loser = 1 - winner
      values_match?([accepted, conflict.or(retryable)], [initial[winner], initial[loser]]) &&
        values_match?([accepted, conflict], [retries[winner], retries[loser]]) &&
        values_match?(have_stored_metric_points(requests[winner], started, inspected), rows)
    end
  end
end

RSpec::Matchers.define :have_metric_source do |instance, queue|
  match do |series|
    source = series.resource.resource.attributes.find { |attribute| attribute.key == 'service.instance.id' }
    label = series.attributes.find { |attribute| attribute.key == 'queue' }
    source&.value&.string_value == instance && label&.value&.string_value == queue && series.scope.scope.version == '1.0'
  end
end

RSpec::Matchers.define :have_metric_rates do |expected|
  match do |buckets|
    rates = buckets.map { |bucket| bucket.double_value if bucket.measurement == :double_value }
    values_match?(expected, rates)
  end
end

RSpec::Matchers.define :have_http_metric_rate do |code, rate|
  match do |series|
    label = series.attributes.find { |attribute| attribute.key == 'http.response.status_code' }
    bucket = series.buckets[1]
    label&.value&.int_value == code && bucket.measurement == :double_value && bucket.double_value == rate
  end
end
