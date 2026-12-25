# frozen_string_literal: true

module Einblick
  module Metrics
    # Publishes worker metrics across namespaces, replacements and changes in request status.
    module World
      def publish_late_http_failures(temporality)
        publish_metric_query_fixture do |request|
          successes, failures = request.resource_metrics.to_a
          extend_http_successes(successes)
          delay_failure_readings(failures, temporality)
        end
      end

      def publish_incomplete_http_report
        publish_metric_query_fixture do |request|
          worker, other = request.resource_metrics.to_a
          http = request_histogram(worker, 'http.server.request.duration')
          http.aggregation_temporality = :AGGREGATION_TEMPORALITY_CUMULATIVE
          first, last = http.data_points.to_a
          last.start_time_unix_nano = first.start_time_unix_nano
          failure = request_histogram(other, 'http.server.request.duration').data_points.first
          http.data_points.replace([first, failure, last])
        end
      end

      def publish_idle_requests_with_changed_bounds
        publish_grpc_request_readings('idle') { |points| points.last.explicit_bounds[0] = 0.04 }
      end

      def publish_namespaced_runtime
        publish_runtime_overview do |resource|
          id = instance_id_attribute(resource).value
          set_service_namespace(resource, id.string_value)
          id.string_value = 'worker-a'
        end
      end

      def publish_worker_replacement(namespace: nil)
        publish_metric_query_fixture do |request|
          resources = request.resource_metrics
          scopes = resources.first.scope_metrics
          scopes.concat(outbound_request_metrics)
          scopes.concat(metric_query_fixture('metric_clients').resource_metrics.first.scope_metrics.to_a)
          resources.concat(replacement_workers(request, namespace: namespace))
        end
        @metric_range['end_time'] = metric_time(7)
      end

      def publish_anonymous_worker_replacement
        publish_metric_query_fixture do |request|
          resources = request.resource_metrics
          replacements = replacement_workers(request)
          resources.each do |worker|
            identify_host(worker)
            worker.scope_metrics.replace(worker.scope_metrics.select { |scope| scope.metrics.any?(&:histogram) })
          end
          resources.concat(replacements)
        end
        @metric_range['end_time'] = metric_time(7)
      end

      private

      def outbound_request_metrics
        outbound = metric_query_fixture('metric_outbound').resource_metrics.first
        http = request_histogram(outbound, 'http.client.request.duration')
        http.data_points.replace(http.data_points.select do |point|
          point.time_unix_nano > @metric_base && point.attributes.none? { |attr| attr.key == 'otel.metric.overflow' }
        end)
        outbound.scope_metrics.to_a
      end

      def replacement_workers(request, namespace: nil)
        replacement = Google::Protobuf.deep_copy(request)
        shift_metric_points(replacement, @metric_base + 4_000_000_000)
        workers = replacement.resource_metrics.to_a
        report_rate_limit(workers.last)
        return workers.each { |worker| set_service_namespace(worker, namespace) } if namespace

        workers.each do |resource|
          id = instance_id_attribute(resource).value
          id.string_value = "new-#{id.string_value}"
        end
      end

      def set_service_namespace(resource, namespace)
        key_value = Opentelemetry::Proto::Common::V1::KeyValue
        resource.resource.attributes << key_value.new(key: 'service.namespace', value: { string_value: namespace })
      end

      def report_rate_limit(worker)
        histogram = request_histogram(worker, 'http.server.request.duration')
        histogram.data_points.each do |point|
          code = point.attributes.find { |attr| attr.key == 'http.response.status_code' }
          code.value.int_value = 429
        end
      end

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
