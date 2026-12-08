# frozen_string_literal: true

module Einblick
  module Site
    CATALOG_SERVICES = {
      '@site_catalog_search' => { 'transports' => [] },
      '@dashboard' => { 'transports' => %w[http grpc], 'display_name' => 'Dashboard fixture' },
      '@worker_dashboard' => { 'transports' => [], 'display_name' => 'Dashboard fixture' },
      '@worker_a_dashboard' => {
        'transports' => %w[http grpc], 'display_name' => 'Dashboard fixture',
        'resource_attributes' => { 'service.instance.id' => 'worker-a' }
      }
    }.freeze

    # Give each selected catalog scenario its own service before Nonnative starts.
    def self.configure_catalog(cases)
      services = cases.filter_map do |scenario|
        tag = CATALOG_SERVICES.keys.find { |name| scenario.match_tags?(name) }
        CATALOG_SERVICES.fetch(tag).merge('id' => scenario.id) if tag
      end
      return if services.empty?

      file = catalog_config(services)
      Nonnative.configuration.process_by_name('server').command = -> { Startup.server_command(file.path) }
    end

    def self.catalog_config(services)
      config = YAML.safe_load_file('.config/server.yaml')
      config.fetch('services').concat(services)
      file = Tempfile.new(['site-catalog-', '.yaml'], 'reports')
      file.write(YAML.dump(config))
      file.close
      file
    end

    # Selects services and follows navigation in the investigation forms.
    module World
      def prepare_catalogued_logs
        prepare_searchable_logs(service: @catalog_service)
      end

      def prepare_recent_catalogued_logs
        prepare_recent_filtered_logs(service: @catalog_service)
      end

      def investigate_trace_services(service, peer)
        with_service_names([peer, service]) do
          @service_searches = search_pages_by_service(service)
          logs = @service_searches.first
          peer_logs = submit_service_search(logs, peer)
          @service_views = { service => switch_trace_views(logs), peer => switch_trace_views(peer_logs) }
        end
      end

      def switch_recent_views
        logs = site_client.open('/logs?window=15m', 'en')
        @recent_from_logs, @recent_back_to_logs = switch_trace_views(logs)
      end

      private

      def search_pages_by_service(service)
        range = URI.encode_www_form(@trace_range)
        %w[logs traces].map do |page|
          response = site_client.open("/#{page}?#{range}", 'en')
          submit_service_search(response, service)
        end
      end

      def switch_trace_views(logs)
        traces = follow_query_tab(logs, 'traces')
        [traces, follow_query_tab(traces, 'logs')]
      end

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
