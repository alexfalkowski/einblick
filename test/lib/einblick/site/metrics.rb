# frozen_string_literal: true

module Einblick
  module Site
    # Opens the service catalog and dashboard through the existing MVC client.
    module World
      def publish_catalog_runtime_metrics(services)
        services.split(', ').each { |service| publish_metric_query_fixture('metric_runtime_precision', service: service) }
      end

      def open_catalog_metrics
        grpc = { 'id' => 'grpc-only', 'transports' => ['grpc'] }
        worker = { 'id' => 'worker', 'transports' => [] }
        with_service_choices([grpc, worker]) do
          @default_metrics = site_client.open_query('/metrics', 'en')
          @catalog_metrics = %w[web bezeichner worker].to_h do |service|
            [service, site_client.open_query("/metrics?service=#{service}", 'en')]
          end
          @catalog_metrics['grpc-only'] = submit_service_search(@catalog_metrics.fetch('web'), 'grpc-only')
        end
      end

      def open_service_metrics(range, filters: {})
        form = range == 'fixed' ? @metric_range : { 'window' => '7d' }
        selection = form.merge('service' => @metric_service).merge(filters)
        @response = site_client.open_query("/metrics?#{URI.encode_www_form(selection)}", 'en')
      end

      def open_metrics_with_result_limit(limit)
        entry = { 'id' => @metric_service, 'transports' => [], 'display_name' => 'Dashboard fixture' }
        with_service_choices([entry], max_results: limit) { open_service_metrics('fixed') }
      end

      def publish_client_readings(end_second: 3)
        publish_metric_query_fixture('metric_clients')
        @metric_range['end_time'] = metric_time(end_second)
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

      def select_and_clear_metric_instance(id, range)
        @unfiltered_metrics = open_service_metrics(range, filters: { 'protocol' => 'http' })
        @instance_metrics, @response = select_and_clear_instance(@unfiltered_metrics, id)
      end

      def open_worker_bucket(instance)
        @instance_metrics = open_service_metrics('fixed', filters: { 'instance' => instance })
        @response = site_client.open_metric_bucket(@instance_metrics, 'en')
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
                      site_client.open_query('/metrics?service=web', languages)
                    else
                      site_client.submit('/metrics', { 'service' => 'web' }, languages)
                    end
      end

      def request_metrics_past_query_deadline
        config = YAML.safe_load_file(Startup.profile_config('query_timeout'))
        config['services'] = [{ 'id' => 'web', 'transports' => ['http'] }]
        with_config_file(config) do |config_path|
          with_server_config(config_path) do
            @metrics_page = site_client.open('/metrics?service=web', 'es')
            @response, @metrics_full_timeout = site_client.request_initial_metrics(@metrics_page, 'es')
            @metrics_failure = metrics_failure_for(@response.headers.fetch(:request_id))
          end
        end
      end

      def attempt_catalog_start(entries)
        config = YAML.safe_load_file(Startup.config_path)
        config['services'] = JSON.parse(entries)
        Tempfile.create(['services-', '.json']) do |file|
          File.write(file.path, JSON.generate(config))
          attempt_server_start(file.path)
        end
      end

      private

      def metrics_failure_for(request_id)
        records = File.foreach('reports/server.log').lazy.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
        records.find { |record| record['msg'] == 'service metrics query failed' && record['request_id'] == request_id }
      end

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
