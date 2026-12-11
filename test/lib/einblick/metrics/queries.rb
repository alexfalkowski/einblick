# frozen_string_literal: true

module Einblick
  module Metrics
    # Calls the versioned metric operations over protobuf JSON.
    class HTTP < Nonnative::HTTPClient
      def request_metrics(method, filters)
        post("einblick.v1.Service/#{method}", JSON.generate(filters),
             headers: { accept: 'application/pbjson', content_type: 'application/pbjson' },
             read_timeout: 10, open_timeout: 10)
      end
    end

    # Publishes a service-specific fixture and reads its instruments through the public API.
    module World
      def publish_metric_query_fixture(name = 'metric_charts', seconds_ago: 10,
                                       service: @catalog_service || SecureRandom.uuid, separate_instruments: false)
        @metric_service = service
        @metric_base = (Time.now.to_i - seconds_ago) * 1_000_000_000
        request = metric_query_fixture(name)
        yield request if block_given?
        export_metric_fixture(request, separate_instruments)
        @metric_range = { 'start_time' => metric_time(1), 'end_time' => metric_time(6) }
      end

      def publish_runtime_instances_at_different_times
        publish_metric_query_fixture
        earlier = metric_query_fixture('metric_runtime_precision', @metric_base - 60_000_000_000)
        expect(send_metric_export(earlier).partial_success).to be_nil
      end

      def request_metrics_with_expired_budget
        query = metric_request(observed_metric('queue.depth'), 'LAST_VALUE')
        with_server_profile('query_timeout') do
          offset = File.size('reports/server.log')
          @metric_discovery_timeout = metric_http_request('ListMetrics', @metric_range.merge('service' => @metric_service))
          @metric_query_timeout = metric_http_request('QueryMetrics', query)
          @query_diagnostics = local_diagnostics(offset)
        end
      end

      def publish_last_timestamp_allocation
        last = (2**64) - 1
        publish_metric_query_fixture('metric_runtime_precision') do |request|
          metric_points(request).last.time_unix_nano = last
        end
        @metric_range = { 'start_time' => query_time(last), 'end_time' => query_time(last + 1) }
      end

      def publish_anonymous_filesystems
        publish_metric_query_fixture('metric_filesystems') do |usage|
          capacity = metric_query_fixture('metric_filesystems')
          keep_host_measurement(capacity, 'system.filesystem.limit')
          keep_host_measurement(usage, 'system.filesystem.usage')
          usage.resource_metrics.each do |resource|
            attributes = resource.resource.attributes
            attributes.replace(attributes.reverse)
          end
          expect(send_metric_export(capacity).partial_success).to be_nil
        end
      end

      private

      def keep_host_measurement(request, name)
        request.resource_metrics.each do |resource|
          identify_host(resource)
          metrics = resource.scope_metrics.first.metrics
          metrics.replace(metrics.select { |metric| metric.name == name })
        end
        metric_points(request).each { |point| use_shared_device_name(point) }
      end

      def use_shared_device_name(point)
        device = point.attributes.find { |attr| attr.key == 'system.device.name' }
        device.value.string_value = '/dev/data' if device&.value&.string_value == '/dev/replacement'
      end

      def identify_host(resource)
        id = resource.resource.attributes.find { |attr| attr.key == 'service.instance.id' }
        id.key = 'host.name'
      end

      def metric_query_fixture(name = 'metric_charts', first_sample = @metric_base)
        fixture = File.read("fixtures/#{name}.json").gsub('fixture-service', @metric_service)
        request = Einblick::OTLP.request_type('metrics').decode_json(fixture)
        shift_metric_points(request, first_sample)
        request
      end

      def metric_time(seconds)
        query_time(@metric_base + (seconds * 1_000_000_000))
      end

      def metric_grpc(method, type, filters)
        client = Einblick::V1::Service::Stub.new('localhost:12000', :this_channel_is_insecure, channel_args: Einblick.user_agent)
        client.public_send(method, type.decode_json(JSON.generate(filters)), deadline: Time.now + 4)
      end

      def metric_http_request(method, filters)
        @metric_client ||= HTTP.new('http://localhost:11000')
        @metric_client.request_metrics(method, filters)
      end

      def metric_http(method, type, filters)
        response = metric_http_request(method, filters)
        expect(response.code).to eq(200)
        type.decode_json(response.body)
      end

      def list_metrics(filters = {})
        metric_http('ListMetrics', Einblick::V1::ListMetricsResponse, { 'service' => @metric_service }.merge(filters))
      end

      def query_metric(instrument, calculation, overrides = {})
        filters = metric_request(instrument, calculation).merge(overrides)
        metric_grpc(:query_metrics, Einblick::V1::QueryMetricsRequest, filters)
      end

      def metric_request(instrument, calculation)
        @metric_range.merge('metric' => JSON.parse(instrument.to_json), 'calculation' => "METRIC_CALCULATION_#{calculation}")
      end

      def observed_metric(name, temporality = nil)
        @observed_metrics ||= list_metrics.metrics
        @observed_metrics.find { |metric| metric.name == name && (temporality.nil? || metric.aggregation_temporality == temporality) }
      end
    end
  end
end
