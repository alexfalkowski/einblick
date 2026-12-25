# frozen_string_literal: true

module Einblick
  module Metrics
    # Publishes interval and distribution cases and queries the resulting chart buckets.
    module World
      def publish_runtime_overview
        publish_metric_query_fixture do |request|
          request.resource_metrics.each_with_index do |resource, index|
            yield resource if block_given?
            runtime = resource.scope_metrics.find { |scope| scope.scope.name.end_with?('/runtime') }
            runtime.metrics.concat(runtime_levels(index + 1))
          end
        end
      end

      def publish_anonymous_runtime
        publish_runtime_overview do |resource|
          identify_host(resource)
        end
      end

      def publish_requests_started_before_retention
        publish_grpc_request_readings { |points| prepare_requests_without_retained_baseline(points) }
      end

      def publish_requests_with_decreasing_bucket
        publish_grpc_request_readings do |points|
          predecessor, current = points.to_a
          predecessor.count = 4
          predecessor.bucket_counts[0] = 4
          current.bucket_counts[0] = 3
          current.bucket_counts[1] = 2
        end
      end

      def publish_job_durations_with_gap(temporality)
        @metric_base = (Time.now.to_i.div(60) - 4) * 60 * 1_000_000_000
        expect(send_metric_export(job_duration_fixture(temporality)).partial_success).to be_nil
        @metric_range = { 'start_time' => metric_time(0), 'end_time' => metric_time(180) }
      end

      def query_job_durations
        instrument = observed_metric('job.duration')
        @job_rates = query_metric(instrument, 'RATE').time_series.first.buckets
        @job_percentiles = query_metric(instrument, 'PERCENTILES').time_series.first.buckets
      end

      def publish_mixed_counter
        request = metric_query_fixture('metric_mixed_counter')
        expect(send_metric_export(request).partial_success).to be_nil
      end

      def query_mixed_counter
        @mixed_rates = query_metric(observed_metric('mixed.allocations'), 'RATE').time_series.first.buckets
      end

      def publish_delta_distributions
        request = metric_query_fixture('metric_distributions', @metric_base + 1_000_000_000)
        expect(send_metric_export(request).partial_success).to be_nil
      end

      def query_delta_distributions
        metric = observed_metric('work.size')
        worker = { 'service_instance_id' => 'busy' }
        @distribution = first_metric_bucket(metric, 'PERCENTILES', worker)
        @merged_distribution = first_metric_bucket(metric, 'PERCENTILES', combined)
        @unknown_rate = first_metric_bucket(metric, 'RATE', worker)
      end

      private

      def publish_grpc_request_readings(instance = 'busy')
        publish_metric_query_fixture('metric_fast_requests') do |request|
          worker = request.resource_metrics.find { |resource| instance_id_attribute(resource).value.string_value == instance }
          yield request_histogram(worker, 'rpc.server.call.duration').data_points
        end
      end

      def prepare_requests_without_retained_baseline(points)
        start = retention_cutoff - 60_000_000_000
        finishes = [@metric_base + 2_000_000_000, @metric_base + 2_500_000_000]
        points.zip(finishes).each do |point, finish|
          point.start_time_unix_nano = start
          point.time_unix_nano = finish
          # Both readings include one slower call from the unknown interval.
          point.bucket_counts[0] -= 1
          point.bucket_counts[1] += 1
        end
      end

      def runtime_levels(scale)
        types = Opentelemetry::Proto::Metrics::V1
        readings = [['go.memory.used', 'By', 150 << 20], ['go.goroutine.count', '{goroutine}', 6], ['go.memory.allocated', 'By', 2 << 20]]
        readings.map do |name, unit, value|
          points = runtime_samples(name, value, scale)
          sum = types::Sum.new(aggregation_temporality: :AGGREGATION_TEMPORALITY_CUMULATIVE, data_points: points,
                               is_monotonic: name == 'go.memory.allocated')
          types::Metric.new(name: name, unit: unit, sum: sum)
        end
      end

      def runtime_samples(name, value, scale)
        type = Opentelemetry::Proto::Metrics::V1::NumberDataPoint
        points = [type.new(time_unix_nano: @metric_base + 2_000_000_000, as_int: value * scale)]
        points.first.start_time_unix_nano = @metric_base + 1_000_000_000 if name == 'go.memory.allocated'
        if name == 'go.memory.used'
          reading = scale == 1 ? Float::INFINITY : value * scale
          points << type.new(time_unix_nano: @metric_base + 3_000_000_000, as_double: reading)
        end
        points
      end

      def job_duration_fixture(temporality)
        request = metric_query_fixture('metric_gaps', @metric_base + 10_000_000_000)
        histogram = request.resource_metrics.first.scope_metrics.first.metrics.first.histogram
        histogram.aggregation_temporality = :"AGGREGATION_TEMPORALITY_#{temporality.upcase}"
        request
      end

      def first_metric_bucket(metric, calculation, filters)
        query_metric(metric, calculation, filters).time_series.first.buckets.first
      end
    end
  end
end
