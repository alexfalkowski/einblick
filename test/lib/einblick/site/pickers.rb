# frozen_string_literal: true

module Einblick
  module Site
    # Exercises the instance and operation links on the signal search pages.
    module World
      def prepare_reporting_instances
        @metric_service = @catalog_service
        @metric_base = (Time.now.to_i - 20) * 1_000_000_000
        early, = publish_linked_trace('grpc', 'earlier')
        publish_linked_log(early, 'earlier', 'grpc', 'older log')
        @metric_base += 5_000_000_000
        root, = publish_linked_trace('grpc', 'trace-only')
        publish_linked_log(root, 'log-only', 'grpc', 'log-only request')
        shared, = publish_linked_trace('grpc', 'shared')
        publish_linked_log(shared, 'shared', 'grpc', 'shared request')
      end

      def select_reporting_instance(page, worker)
        @instance_filters = reporting_instance_filters(page)
        filters = @instance_filters.merge('instance' => 'shared')
        @initial_search = site_client.open("/#{page.downcase}?#{URI.encode_www_form(filters)}", 'en')
        @selected_search, @cleared_search = select_and_clear_filter(@initial_search, :instance, worker)
      end

      def prepare_operation_search
        @metric_service = @catalog_service
        @metric_base = (Time.now.to_i - 20) * 1_000_000_000
        publish_operations_outside_selection
        publish_root_operation('GET /orders', error: false)
        publish_root_operation('GET /health', duration_ns: 100)
        publish_root_operation('POST /orders')
        publish_root_operation('POST /orders/preview', offset: 1)
        publish_root_operation('POST /orders/preview', offset: 2)
      end

      def switch_trace_operation(operation)
        @operation_filters = operation_filters
        page = site_client.open("/traces?#{URI.encode_www_form(@operation_filters)}", 'en')
        next_page = Nokogiri::HTML5(page.body).at_css('#results a.next')
        @initial_search = site_client.submit(next_page['hx-put'], {}, 'en')
        @selected_search, @cleared_search = select_and_clear_filter(@initial_search, :operation, operation)
      end

      private

      def publish_operations_outside_selection
        publish_linked_trace('http', 'worker-a')
        publish_linked_trace('grpc', 'worker-b')
        publish_root_operation('Other service', service: 'other')
        publish_root_operation('Earlier request', offset: -1)
        publish_root_operation('Later request', offset: 5)
      end

      def operation_filters
        {
          'service' => @catalog_service, 'instance' => 'worker-a', 'protocol' => 'grpc', 'page_size' => '1',
          'start_time' => Time.iso8601(metric_time(0)).utc.iso8601, 'end_time' => Time.iso8601(metric_time(5)).utc.iso8601,
          'min_duration' => '1ms', 'status' => 'STATUS_CODE_ERROR'
        }
      end

      def publish_root_operation(name, offset: 0, service: @catalog_service, error: true, duration_ns: 1_000_000)
        request = representative_export('traces', marker: name)
        request.resource_spans.each { |source| set_investigation_source(source.resource, 'worker-a', service: service) }
        spans = trace_spans(request)
        align_operation_spans(spans, offset)
        root = spans.first
        root.end_time_unix_nano = root.start_time_unix_nano + duration_ns
        root.status = nil unless error
        publish_query_trace(request)
      end

      def align_operation_spans(spans, offset)
        start = @metric_base + (offset * 1_000_000_000)
        spans.each { |span| shift_span_times(span, start - span.start_time_unix_nano) }
      end

      def select_and_clear_filter(page, name, value)
        picker = Nokogiri::HTML5(page.body).at_css("details[data-#{name}-options]:not([hidden])")
        link = picker.css('a[href]').find { |option| option.text == value }
        selected = site_client.open(link['href'], 'en')
        [selected, follow_site_link(selected, "a[data-clear-#{name}]")]
      end

      def reporting_instance_filters(page)
        filter = page == 'Logs' ? { 'text' => 'log-only request' } : { 'operation' => 'trace-only grpc root' }
        filter.merge('service' => @metric_service, 'protocol' => 'grpc', 'page_size' => '1',
                     'start_time' => Time.iso8601(metric_time(1)).utc.iso8601, 'end_time' => Time.iso8601(metric_time(6)).utc.iso8601)
      end
    end
  end
end
