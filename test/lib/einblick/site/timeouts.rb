# frozen_string_literal: true

module Einblick
  module Site
    # Exercises HTTP rate limits, query deadlines and recovery after a failed search.
    module World
      def reach_http_request_limit
        with_one_http_request_per_minute do
          url = '/logs?service=web'
          expect(site_client.open(url, 'en').code).to eq(200)
          @limited_page = site_client.open(url, 'en')
          @limited_search = site_client.submit('/logs', { 'service' => 'web' }, 'es')
          @limited_client = site_client.open(url, 'en', headers: { accept: 'application/pbjson' })
        end
      end

      def request_views_with_expired_query_budget(views, retention_hours)
        with_expired_query_budget(retention_hours) { request_timed_out_views(views, retention_hours * 3600) }
      end

      def request_activity_with_query_budgets
        offset = File.size('reports/server.log')
        @completed_activity = request_standalone_activity
        with_server_profile('query_timeout') do
          @timed_out_activity = request_standalone_activity
          responses = @completed_activity.values + @timed_out_activity.values
          request_ids = responses.map { |response| response.headers.fetch(:request_id) }
          @activity_diagnostics = local_diagnostics(offset).select { |record| request_ids.include?(record['request_id']) }
        end
      end

      def open_saved_searches(searches)
        searches.to_h { |search| [search, site_client.open(search.fetch('link'), 'en')] }
      end

      def retry_saved_searches(searches)
        timed_out = with_expired_query_budget { open_saved_searches(searches) }
        @recovered_searches = timed_out.to_h do |search, page|
          expect(page.code).to eq(503), search.fetch('link')
          [search, site_client.submit_query_form(page, 'en', submitter: 'Search', layout: 'full')]
        end
      end

      # A broken continuation is checked after admission, so the HTTP deadline can expire first.
      def open_broken_log_link_at_http_deadline
        prepare_native_query_work
        investigate_log_outcome('broken link', 'full', 'es')
        expect(@response.code).to eq(400)
        cancel_active_grpc_query { investigate_log_outcome('broken link', 'full', 'es') }
      ensure
        restore_native_query_work
      end

      def submit_trace_with_expired_budget(layout)
        with_server_profile('query_timeout') { investigate_trace(layout, 'es') }
      end

      def retry_log_trace_after_timeout
        logs = open_correlated_logs
        with_server_profile('query_timeout') do
          @timed_out_trace = follow_site_link(logs, '.details-timing .open-trace')
        end
        @linked_trace = site_client.submit_query_form(@timed_out_trace, 'en', submitter: 'Search', layout: 'full')
        @linked_logs = follow_site_link(@linked_trace, '.trace-inspector .related-logs')
      end

      def edit_dates_after_lookup_timeout
        with_server_profile('query_timeout') { @timed_out_trace = site_client.open("/traces?trace_id=#{@trace_id}", 'en') }
        @edited_range = @trace_range.transform_values { |bound| Time.iso8601(bound).floor.iso8601 }
        edits = { 'trace_id' => '', 'start_utc' => @edited_range.fetch('start_time').delete_suffix('Z'),
                  'end_utc' => @edited_range.fetch('end_time').delete_suffix('Z') }
        @response = site_client.submit_query_form(@timed_out_trace, 'en', submitter: 'Search', layout: 'full', edits: edits)
      end

      def retry_timed_out_logs
        @retried_logs = site_client.submit_query_form(@response, 'en', submitter: 'Buscar', layout: 'full')
      end

      private

      def request_standalone_activity
        %w[log trace].to_h { |signal| [signal, site_client.open("/#{signal}s/activity", 'es')] }
      end

      def with_one_http_request_per_minute(&)
        config = YAML.safe_load_file(Startup.config_path)
        limiter = config.fetch('transport').fetch('http').fetch('limiter')
        limiter.merge!('kind' => 'ip', 'tokens' => 1, 'interval' => '1m')
        limiter['paths'] = { 'GET /sign-in' => { 'tokens' => 2 }, 'POST /sign-in' => { 'tokens' => 1 } }
        with_config_file(config) { |path| with_server_config(path, &) }
      end

      def with_expired_query_budget(retention_hours = nil, &)
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('queries')['timeout'] = '1ns'
        config.fetch('queries')['retention'] = "#{retention_hours}h" if retention_hours
        with_config_file(config) { |path| with_server_config(path, &) }
      end

      def request_timed_out_views(views, retention_seconds)
        first_cutoff = Time.now.utc - retention_seconds
        @expired_views = views.to_h do |view|
          url = view.fetch('path')
          [view, view.fetch('method') == 'GET' ? site_client.open(url, 'es') : site_client.submit(url, {}, 'es')]
        end
        @cutoff_range = first_cutoff..(Time.now.utc - retention_seconds)
        retry_saved_trace_search
      end

      def retry_saved_trace_search
        view, @saved_trace_page = @expired_views.find do |request, _|
          request.fetch('method') == 'GET' && request.fetch('path').start_with?('/traces?trace_id=')
        end
        filters = URI.decode_www_form(URI(view.fetch('path')).query).to_h
        @saved_trace_bounds = filters.slice('start_time', 'end_time')
        @retried_trace_search = site_client.submit_query_form(
          @saved_trace_page, 'es', submitter: 'Buscar', layout: 'full', edits: { 'trace_id' => '' }
        )
      end
    end
  end
end
