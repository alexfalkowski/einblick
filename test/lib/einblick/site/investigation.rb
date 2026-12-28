# frozen_string_literal: true

module Einblick
  module Site
    # Follows investigation links between views and into chart intervals.
    module World
      def open_protocol_view(view, service, protocol)
        filters = URI.encode_www_form(service: service, protocol: protocol)
        @response = site_client.open("/#{view}?#{filters}", 'en')
      end

      def open_metrics_range_link(start_days, end_days)
        now = Time.now.utc
        bounds = { start_time: (now - (start_days * 86_400)).iso8601, end_time: (now - (end_days * 86_400)).iso8601 }
        @response = site_client.open("/metrics?#{URI.encode_www_form(bounds)}", 'en')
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

      def select_request_bucket(protocol, second, instance = nil)
        start_time = Time.iso8601(metric_time(second)).iso8601
        @linked_selection = {
          'service' => @metric_service, 'protocol' => protocol, 'instance' => instance,
          'start_time' => start_time, 'end_time' => Time.iso8601(metric_time(second + 1)).iso8601
        }.compact
        @instance_metrics = open_service_metrics('fixed', filters: @linked_selection.slice('instance'))
        selector = %([data-protocol="#{protocol}"] [data-chart="metrics.traffic"] .metrics-bucket[data-start="#{start_time}"])
        @response = site_client.open_metric_bucket(@instance_metrics, 'en', selector)
      end

      def follow_grpc_bucket_to_logs(instance)
        @bucket_metrics = select_request_bucket('grpc', 2, instance)
        @bucket_logs = follow_query_tab(@bucket_metrics, 'logs')
      end

      def return_to_metrics_through_trace
        @waterfall = follow_site_link(@bucket_logs, '.details-timing .open-trace')
        @related_logs = follow_site_link(@waterfall, '.trace-inspector .related-logs')
        @response = follow_query_tab(@related_logs, 'metrics')
      end

      def inspect_deployment_activity
        @deployment_fragment = site_client.submit_query_form(@deployment_pages.first, 'en', submitter: 'Search')
        results = Nokogiri::HTML5.fragment(@deployment_fragment.body)
        next_page = results.at_css('#results a.next[href]')
        @deployment_continuation = site_client.submit(next_page['hx-put'], {}, 'en')
        @deployment_bucket = results.at_css('.activity-bar:not([data-count="0"])')
        @deployment_bucket_page = site_client.open(@deployment_bucket['href'], 'en')
      end

      private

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

      def set_investigation_source(resource, instance, service: @metric_service)
        attributes = resource.attributes
        attributes.find { |attribute| attribute.key == 'service.name' }.value.string_value = service
        attributes.find { |attribute| attribute.key == 'service.instance.id' }.value.string_value = instance
      end
    end
  end
end
