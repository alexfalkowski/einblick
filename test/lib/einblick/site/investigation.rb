# frozen_string_literal: true

module Einblick
  module Site
    # Publishes and follows a cross-signal request using the dashboard's fixture window.
    module World
      def open_protocol_view(view, service, protocol)
        filters = URI.encode_www_form(service: service, protocol: protocol)
        @response = site_client.open("/#{view}?#{filters}", 'en')
      end

      def prepare_linked_requests
        publish_metric_query_fixture
        root, @linked_spans = publish_linked_trace('grpc', 'worker-a')
        publish_linked_log(root, 'worker-a', 'grpc', 'selected gRPC request')
        publish_linked_log(root, 'worker-a', nil, 'unclassified worker log')
        http, = publish_linked_trace('http', 'worker-a')
        publish_linked_log(http, 'worker-a', 'http', 'HTTP request')
        other, = publish_linked_trace('grpc', 'worker-b')
        publish_linked_log(other, 'worker-b', 'grpc', 'other instance request')
      end

      def follow_metric_investigation(resource_instance: nil, instance: nil)
        start_time = Time.iso8601(metric_time(2)).iso8601
        end_time = Time.iso8601(metric_time(3)).iso8601
        @linked_selection = {
          'service' => @metric_service, 'protocol' => 'grpc', 'instance' => 'worker-a',
          'start_time' => start_time, 'end_time' => end_time
        }
        open_service_metrics('fixed', resource_instance, filters: { 'instance' => instance }.compact) do
          bucket = %([data-protocol="grpc"] [data-chart="metrics.traffic"] .metrics-bucket[data-start="#{start_time}"])
          follow_bucket_signals(site_client.open_metric_bucket(@response, 'en', bucket))
        end
      end

      private

      def follow_bucket_signals(bucket)
        @linked_bucket = bucket
        @bucket_logs = follow_query_tab(bucket, 'logs')
        @bucket_traces = follow_query_tab(@bucket_logs, 'traces')
        @bucket_waterfall = follow_site_link(@bucket_logs, '.log-timing .open-trace')
        @bucket_related_logs = follow_site_link(@bucket_waterfall, '.trace-inspector .related-logs')
        @bucket_metrics = follow_query_tab(@bucket_related_logs, 'metrics')
        @all_protocol_logs = site_client.submit_query_form(@bucket_logs, 'en', edits: { 'protocol' => '' })
      end

      def publish_linked_trace(protocol, instance)
        request = representative_export('traces', marker: "#{instance} #{protocol} root")
        source = request.resource_spans.first
        set_investigation_source(source.resource, instance)
        source.scope_spans.first.scope.name = 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp' if protocol == 'http'
        spans = trace_spans(request)
        align_investigation_spans(spans)
        publish_query_trace(request)
        [spans.first, spans]
      end

      def align_investigation_spans(spans)
        spans.each_with_index do |span, index|
          shift_span_times(span, @metric_base + 2_100_000_000 + (index * 1_000_000_000) - span.start_time_unix_nano)
        end
      end

      def publish_linked_log(root, instance, protocol, message)
        request = representative_export('logs')
        source = request.resource_logs.first
        set_investigation_source(source.resource, instance)
        records = source.scope_logs.first.log_records
        set_linked_log(records, root, protocol, message)
        expect(export_telemetry('logs', request.class.encode(request)).partial_success).to be_nil
      end

      def set_linked_log(records, root, protocol, message)
        record = records.first
        records.replace([record])
        record.time_unix_nano = root.start_time_unix_nano
        record.trace_id = root.trace_id
        record.span_id = root.span_id
        record.body.string_value = message
        return unless protocol

        status = protocol == 'http' ? '200' : 'OK'
        record.attributes.push(*request_attributes(protocol, status, '1ms'))
      end

      def set_investigation_source(resource, instance)
        attributes = resource.attributes
        attributes.find { |attribute| attribute.key == 'service.name' }.value.string_value = @metric_service
        attributes.find { |attribute| attribute.key == 'service.instance.id' }.value.string_value = instance
      end
    end
  end
end
