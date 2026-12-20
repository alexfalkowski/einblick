# frozen_string_literal: true

module Einblick
  module Metrics
    # Publishes request histories with new and interrupted status series.
    module World
      def publish_late_http_failures(temporality)
        publish_metric_query_fixture do |request|
          successes, failures = request.resource_metrics.to_a
          extend_http_successes(successes)
          delay_failure_readings(failures, temporality)
        end
      end

      private

      def request_histogram(resource, name)
        instruments = resource.scope_metrics.flat_map { |scope| scope.metrics.to_a }
        instruments.find { |metric| metric.name == name }.histogram
      end

      def extend_http_successes(resource)
        histogram = request_histogram(resource, 'http.server.request.duration')
        point = Google::Protobuf.deep_copy(histogram.data_points.last)
        point.start_time_unix_nano = point.time_unix_nano
        point.time_unix_nano += 1_000_000_000
        histogram.data_points << point
      end

      def delay_failure_readings(resource, temporality)
        http = request_histogram(resource, 'http.server.request.duration')
        grpc = request_histogram(resource, 'rpc.server.call.duration')
        http.aggregation_temporality = :"AGGREGATION_TEMPORALITY_#{temporality.upcase}"
        later = http.data_points.pop.time_unix_nano
        http.data_points.first.time_unix_nano = later
        grpc.data_points.last.time_unix_nano = later
      end
    end
  end
end
