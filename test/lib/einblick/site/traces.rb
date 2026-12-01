# frozen_string_literal: true

module Einblick
  module Site
    # Follows trace links and requests full and partial views through the browser client.
    module World
      def investigate_trace(layout, languages, selection = { 'trace_id' => @trace_id, 'custom' => '1' })
        filters = @trace_range.merge(selection)
        @response = if layout == 'full'
                      site_client.open("/traces?#{URI.encode_www_form(filters)}", languages)
                    else
                      site_client.submit('/traces', filters, languages)
                    end
      end

      def reopen_trace_with_expired_search
        @trace_range = @trace_range.transform_values { |bound| (Time.iso8601(bound) - (8 * 86_400)).iso8601(9) }
        investigate_trace('full', 'en')
      end

      def bookmark_trace_from_hour_search
        @trace_range['start_time'] = (Time.iso8601(@trace_range.fetch('end_time')) - 3600).iso8601(9)
        filters = @trace_range.merge('operation' => @trace_records.first.name, 'custom' => '1')
        page = site_client.open("/traces?#{URI.encode_www_form(filters)}", 'en')
        @trace_bookmark = Nokogiri::HTML5(page.body).at_css('.trace-row a.open-trace')['href']
      end

      def bookmark_trace_from_rolling_form
        page = site_client.open('/traces?window=1h', 'en')
        response = site_client.submit_query_form(page, 'en', layout: 'full', submitter: 'Search', edits: { 'trace_id' => @trace_id })
        @trace_bookmark = URI(response.request.url).request_uri
        @trace_range = URI.decode_www_form(URI(response.request.url).query).to_h.slice('start_time', 'end_time')
      end

      def reopen_trace_bookmark(minutes)
        with_server_profile("query_range_#{minutes}m") { @response = site_client.open(@trace_bookmark, 'en') }
      end

      def search_pages_by_service(service)
        range = URI.encode_www_form(@trace_range.merge('custom' => '1'))
        @service_searches = %w[logs traces].map do |page|
          response = site_client.open("/#{page}?#{range}", 'en')
          site_client.submit_query_form(response, 'en', submitter: 'Search', layout: 'full') do |form|
            form.at_css('input[type=text][name=service]:not([readonly]):not([disabled])')['value'] = service
          end
        end
      end

      def open_trace_from_paged_search
        filters = @trace_range.merge('operation' => @trace_records.first.name, 'custom' => '1', 'page_size' => '1')
        page = site_client.open("/traces?#{URI.encode_www_form(filters)}", 'en')
        link = Nokogiri::HTML5(page.body).at_css('.trace-row a.open-trace')['href']
        @trace_drawer = site_client.submit(link, {}, 'en')
        @trace_reloaded = site_client.open(link, 'en')
      end

      def filter_by_span_duration(duration)
        investigate_trace('full', 'en', 'min_duration' => duration, 'operation' => @trace_records.first.name)
      end

      def reopen_rolling_trace_search
        first = site_client.open('/traces?window=15m', 'en')
        reload = Nokogiri::HTML5(first.body).at_css('#results')['data-query-url']
        @response = site_client.open(reload, 'en')
      end

      def trace_activity_for_operation(status = nil)
        filters = @trace_range.merge('operation' => @operation, 'page_size' => '1')
        filters['status'] = status if status
        @trace_activity_page = site_client.open("/traces?#{URI.encode_www_form(filters)}", 'en')
        results = Nokogiri::HTML5(@trace_activity_page.body).at_css('#results')
        @trace_activity_fragment = site_client.open(results['data-activity-url'], 'en')
        @trace_activity_partial = site_client.submit('/traces', filters, 'en')
      end

      def switch_recent_views
        first = site_client.open('/logs?window=15m', 'en')
        @recent_from_logs = follow_query_tab(first, 'traces')
        @recent_back_to_logs = follow_query_tab(@recent_from_logs, 'logs')
      end

      def submit_trace_with_expired_budget
        with_server_profile('query_timeout') { investigate_trace('partial', 'es') }
      end

      def acknowledge_correlated_log
        acknowledge_query_trace
        request = representative_export('logs')
        record = log_query_records(request).first
        record.trace_id = @trace_records.first.trace_id
        record.time_unix_nano = @trace_records.last.start_time_unix_nano
        prepare_export('logs', request)
        expect(export_telemetry('logs', @payload).partial_success).to be_nil
      end

      def switch_trace_views(service)
        @selected_service = service
        filters = @trace_range.merge('service' => service, 'custom' => '1')
        first = site_client.open("/logs?#{URI.encode_www_form(filters)}", 'en')
        @from_logs = follow_query_tab(first, 'traces')
        @back_to_logs = follow_query_tab(@from_logs, 'logs')
      end

      def follow_trace_from_log
        @log_range = @trace_range.merge('start_time' => query_time(@trace_records.last.start_time_unix_nano))
        @log_filters = { 'service' => 'e01-client', 'severity' => 'INFO', 'text' => 'representative local log', 'trace_id' => @trace_id }
        filters = @log_range.merge(@log_filters, 'custom' => '1')
        logs = site_client.open("/logs?#{URI.encode_www_form(filters)}", 'en')
        @linked_trace = follow_site_link(logs, '.log-timing .open-trace')
        @linked_logs = follow_site_link(@linked_trace, '.trace-inspector .related-logs')
      end

      private

      def follow_query_tab(page, view)
        follow_site_link(page, ".query-navigation [data-view='#{view}']")
      end

      def follow_site_link(page, selector)
        link = Nokogiri::HTML5(page.body).at_css(selector)
        site_client.open(link['href'], 'en')
      end
    end
  end
end
