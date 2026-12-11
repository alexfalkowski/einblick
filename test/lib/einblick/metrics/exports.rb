# frozen_string_literal: true

module Einblick
  module Metrics
    # Builds OTLP test fixtures and exercises metric exports.
    module World
      def publish_pool_overflow
        publish_metric_query_fixture('metric_pool_coverage')
        expect(send_metric_export(metric_query_fixture('metric_pool_overflow')).partial_success).to be_nil
      end

      def export_repeated_metric_names
        instruments = @request.resource_metrics.first.scope_metrics.flat_map { |scope| scope.metrics.to_a }
        export_with_conflicting_names(instruments, 'metric_descriptors', 'metric_name')
      end

      def prepare_mixed_metric_export
        prepare_metric_export
        scope = @request.resource_metrics.first.scope_metrics.first
        invalid = Google::Protobuf.deep_copy(scope.metrics.first)
        invalid.gauge.data_points.first.time_unix_nano = 0
        scope.metrics.push(unsupported_histogram, invalid)
        prepare_export('metrics', @request)
      end

      def prepare_schema_scoped_export
        prepare_metric_export
        scopes = @request.resource_metrics.first.scope_metrics
        original = scopes.first
        original.schema_url = 'https://example.org/schema/v1'
        revised = Google::Protobuf.deep_copy(original)
        revised.schema_url = 'https://example.org/schema/v2'
        scopes.replace([original, revised])
        prepare_export('metrics', @request)
      end

      def replay_schema_scoped_export
        @original_response = send_metric_export(@request)
        @original_metric_acknowledged_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        @response = send_metric_export(@request)
        inspect_metric_storage
      end

      def prepare_invalid_metric_export
        prepare_metric_export
        metric_points(@request).each { |point| point.time_unix_nano = 0 }
        prepare_export('metrics', @request)
      end

      def prepare_empty_histogram_export
        prepare_metric_export
        scopes = @request.resource_metrics.first.scope_metrics
        scopes.replace([scopes.last])
        points = histogram_points(@request)
        timestamp = points.first.time_unix_nano
        type = Opentelemetry::Proto::Metrics::V1::HistogramDataPoint
        stale = type.new(time_unix_nano: timestamp, sum: 1, flags: 1)
        empty = type.new(time_unix_nano: timestamp + 1, sum: 1)
        points.replace([stale, empty])
        prepare_export('metrics', @request)
      end

      def retry_corrected_histogram
        @original_response = @response
        histogram_points(@request).last.sum = 0
        corrected = Google::Protobuf.deep_copy(@request)
        points = histogram_points(corrected)
        points.replace([points.last])
        @response = send_metric_export(corrected)
      end

      def prepare_unsigned_metric_export
        prepare_metric_export
        gauge, sum, _, histogram = metric_points(@request)
        gauge.as_double = 1.25
        gauge.start_time_unix_nano = 1
        gauge.time_unix_nano = (2**64) - 1
        sum.start_time_unix_nano = 0
        use_delta_sum(@request)
        use_unsigned_histogram_count(histogram)
        prepare_export('metrics', @request)
      end

      def export_metrics_with_trace_context
        @metric_export_trace_id = SecureRandom.hex(16)
        traceparent = "00-#{@metric_export_trace_id}-#{SecureRandom.hex(8)}-01"
        prepare_representative_export('metrics')
        response = export_telemetry('metrics', @payload, metadata: { 'traceparent' => traceparent })
        expect(response).to have_attributes(partial_success: nil)
      end

      private

      def histogram_points(request)
        request.resource_metrics.first.scope_metrics.first.metrics.first.histogram.data_points
      end

      def unsupported_histogram
        types = Opentelemetry::Proto::Metrics::V1
        types::Metric.new(
          name: 'synthetic.exp.histogram',
          exponential_histogram: types::ExponentialHistogram.new(data_points: [{ time_unix_nano: 1 }, { time_unix_nano: 2 }])
        )
      end

      def use_delta_sum(request)
        metric = request.resource_metrics.first.scope_metrics[1].metrics.first
        metric.sum.aggregation_temporality = :AGGREGATION_TEMPORALITY_DELTA
      end

      def use_unsigned_histogram_count(histogram)
        histogram.count = (2**64) - 1
        histogram.bucket_counts.replace([1, 2, histogram.count - 3])
      end
    end
  end
end
