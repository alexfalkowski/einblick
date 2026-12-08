# frozen_string_literal: true

module Einblick
  module Site
    DASHBOARD_TAGS = '@dashboard or @worker_dashboard'

    # Register one service per selected dashboard example before Nonnative starts.
    # Each example can query its own readings even when the database contains previous runs.
    def self.configure_dashboards(cases)
      dashboards = cases.filter_map do |scenario|
        next unless scenario.match_tags?(DASHBOARD_TAGS)

        transports = scenario.match_tags?('@worker_dashboard') ? [] : %w[http grpc]
        { 'id' => scenario.id, 'transports' => transports, 'display_name' => 'Dashboard fixture' }
      end
      return if dashboards.empty?

      file = dashboard_config(dashboards)
      Nonnative.configuration.process_by_name('server').command = -> { Startup.server_command(file.path) }
    end

    def self.dashboard_config(dashboards)
      config = YAML.safe_load_file('.config/server.yaml')
      config.fetch('services').concat(dashboards)
      file = Tempfile.new(['dashboard-services-', '.yaml'], 'reports')
      file.write(YAML.dump(config))
      file.close
      file
    end

    # Configures fixture service names and selects them in the investigation forms.
    module World
      def with_catalog_search(&)
        @catalog_service = "query-#{SecureRandom.uuid}"
        with_service_names([@catalog_service], &)
      end

      def prepare_catalogued_logs
        prepare_searchable_logs(service: @catalog_service)
      end

      def prepare_recent_catalogued_logs
        prepare_recent_filtered_logs(service: @catalog_service)
      end

      def search_pages_by_service(service)
        range = URI.encode_www_form(@trace_range)
        with_service_names(%w[e01-peer e01-client]) do
          @service_searches = %w[logs traces].map do |page|
            response = site_client.open("/#{page}?#{range}", 'en')
            submit_service_search(response, service)
          end
        end
      end

      def switch_trace_views(service)
        @selected_service = service
        filters = @trace_range.merge('service' => service)
        with_service_names(%w[e01-peer e01-client]) do
          first = site_client.open("/logs?#{URI.encode_www_form(filters)}", 'en')
          @from_logs = follow_query_tab(first, 'traces')
          @back_to_logs = follow_query_tab(@from_logs, 'logs')
        end
      end

      private

      def with_service_names(names, &)
        with_service_choices(names.map { |name| { 'id' => name, 'transports' => [] } }, &)
      end

      def submit_service_search(response, service)
        site_client.submit_query_form(response, 'en', submitter: 'Search', layout: 'full') do |form|
          options = form.css('select[name=service]:not([disabled]) option')
          options.remove_attr('selected')
          options.find { |option| option['value'] == service }['selected'] = 'selected'
        end
      end

      def with_service_choices(services, max_results: nil, &)
        config = YAML.safe_load_file('.config/server.yaml')
        config['services'] = services + config.fetch('services')
        config.fetch('queries')['max_results'] = max_results if max_results
        Tempfile.create(['site-services-', '.yaml'], 'reports') do |file|
          File.write(file.path, YAML.dump(config))
          with_server_config(file.path, &)
        end
      end
    end
  end
end
