# frozen_string_literal: true

module Einblick
  module Site
    # Exercises the instance links rendered by each signal's search page.
    module World
      def prepare_reporting_instances
        @metric_service = SecureRandom.uuid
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
        with_service_names([@metric_service]) do
          filters = @instance_filters.merge('instance' => 'shared')
          @initial_search = site_client.open("/#{page.downcase}?#{URI.encode_www_form(filters)}", 'en')
          @selected_search, @cleared_search = select_and_clear_instance(@initial_search, worker)
        end
      end

      private

      def select_and_clear_instance(page, worker)
        picker = Nokogiri::HTML5(page.body).at_css('details[data-instance-options]:not([hidden])')
        link = picker.css('a[href]').find { |option| option.text == worker }
        selected = site_client.open(link['href'], 'en')
        clear = Nokogiri::HTML5(selected.body).at_css('a[data-clear-instance]')
        [selected, site_client.open(clear['href'], 'en')]
      end

      def reporting_instance_filters(page)
        filter = page == 'Logs' ? { 'text' => 'log-only request' } : { 'operation' => 'trace-only grpc root' }
        filter.merge('service' => @metric_service, 'protocol' => 'grpc', 'page_size' => '1',
                     'start_time' => Time.iso8601(metric_time(1)).utc.iso8601, 'end_time' => Time.iso8601(metric_time(6)).utc.iso8601)
      end
    end
  end
end
