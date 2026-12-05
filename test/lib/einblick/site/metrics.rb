# frozen_string_literal: true

module Einblick
  module Site
    # Opens the service catalog and dashboard through the existing MVC client.
    module World
      def open_catalog_metrics
        grpc = { 'id' => 'grpc-only', 'transports' => ['grpc'] }
        worker = { 'id' => 'worker', 'transports' => [] }
        with_service_choices([grpc, worker]) do
          @default_metrics = site_client.open('/metrics', 'en')
          @catalog_metrics = %w[web bezeichner worker].to_h do |service|
            [service, site_client.open("/metrics?service=#{service}", 'en')]
          end
          @catalog_metrics['grpc-only'] = submit_service_search(@catalog_metrics.fetch('web'), 'grpc-only')
        end
      end

      def open_service_metrics(range, resource_instance = nil, filters: {}, transports: %w[http grpc], max_results: nil)
        entry = { 'id' => @metric_service, 'transports' => transports, 'display_name' => 'Dashboard fixture' }
        entry['resource_attributes'] = { 'service.instance.id' => resource_instance } if resource_instance
        form = range == 'fixed' ? @metric_range : { 'window' => '7d' }
        selection = form.merge('service' => @metric_service).merge(filters)
        with_service_choices([entry], max_results: max_results) do
          @response = site_client.open("/metrics?#{URI.encode_www_form(selection)}", 'en')
          yield if block_given?
        end
      end

      def publish_client_readings
        publish_metric_query_fixture('metric_clients')
        @metric_range['end_time'] = metric_time(3)
      end

      def publish_filesystems_with_incomplete_instance
        publish_metric_query_fixture('metric_filesystems') do |request|
          metrics = request.resource_metrics.first.scope_metrics.first.metrics
          usage = metrics.find { |metric| metric.name == 'system.filesystem.usage' }
          points = usage.sum.data_points
          points.replace(points.select { |point| uncharted_filesystem_point?(point) })
          metrics.replace([usage])
        end
      end

      def select_filesystem_instance(name, range)
        open_service_metrics(range, filters: { 'protocol' => 'http' }, transports: []) do
          @unfiltered_metrics = @response
          legend = Nokogiri::HTML5(@response.body).at_css('.metrics-filesystem .metrics-series-legend')
          link = legend.css('a.metrics-series-entry').find { |entry| entry.at_css('.metrics-series-label').text == "/data · #{name}" }
          @response = site_client.open(link['href'], 'en')
        end
      end

      def open_worker_bucket(instance)
        open_service_metrics('fixed', filters: { 'instance' => instance }) do
          @instance_metrics = @response
          @response = site_client.open_metric_bucket(@response, 'en')
        end
      end

      def publish_metrics_goroutines
        request = metric_query_fixture
        resources = request.resource_metrics
        resource = resources.first
        scopes = resource.scope_metrics
        scope = scopes[1]
        scope.metrics.replace([goroutine_samples])
        scopes.replace([scope])
        resources.replace([resource])
        expect(send_metric_export(request).partial_success).to be_nil
      end

      def open_localized_metrics(layout, languages)
        @response = if layout == 'full'
                      site_client.open('/metrics?service=web', languages)
                    else
                      site_client.submit('/metrics', { 'service' => 'web' }, languages)
                    end
      end

      def request_metrics_past_query_deadline
        path = '.config/query_timeout.yaml'
        config = YAML.safe_load_file(path)
        config['services'] = [{ 'id' => 'web', 'transports' => ['http'] }]
        Tempfile.create(['metrics-timeout-', '.yaml'], 'reports') do |file|
          File.write(file.path, YAML.dump(config))
          with_server_config(file.path) { open_localized_metrics('partial', 'es') }
        end
      end

      def attempt_catalog_start(entries)
        config = YAML.safe_load_file('.config/server.yaml')
        config['services'] = JSON.parse(entries)
        Tempfile.create(['services-', '.json'], 'reports') do |file|
          File.write(file.path, JSON.generate(config))
          attempt_server_start(file.path)
        end
      end

      private

      def uncharted_filesystem_point?(point)
        point.attributes.any? do |attribute|
          (attribute.key == 'otel.metric.overflow' && attribute.value.bool_value) ||
            (attribute.key == 'system.filesystem.state' && attribute.value.string_value == 'reserved')
        end
      end

      def goroutine_samples
        types = Opentelemetry::Proto::Metrics::V1
        samples = [types::NumberDataPoint.new(time_unix_nano: @metric_base + 2_000_000_000, as_int: 0),
                   types::NumberDataPoint.new(time_unix_nano: @metric_base + 3_000_000_000, flags: 1)]
        sum = types::Sum.new(aggregation_temporality: :AGGREGATION_TEMPORALITY_CUMULATIVE, data_points: samples)
        types::Metric.new(name: 'go.goroutine.count', unit: '{goroutine}', sum: sum)
      end
    end
  end
end
