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
      def publish_metric_query_fixture(name = 'metric_charts')
        @metric_service = SecureRandom.uuid
        @metric_base = (Time.now.to_i - 10) * 1_000_000_000
        request = metric_query_fixture(name)
        yield request if block_given?
        prepare_export('metrics', request)
        expect(export_telemetry('metrics', @payload).partial_success).to be_nil
        @metric_range = { 'start_time' => metric_time(1), 'end_time' => metric_time(6) }
      end

      def publish_named_filesystem_instances
        publish_metric_query_fixture('metric_filesystems') do |request|
          host, pod = request.resource_metrics.map { |metrics| metrics.resource.attributes }
          key_value = Opentelemetry::Proto::Common::V1::KeyValue
          host << key_value.new(key: 'host.name', value: { string_value: 'worker-host' })
          pod << key_value.new(key: 'host.name', value: { string_value: 'worker-node' })
          pod << key_value.new(key: 'k8s.pod.name', value: { string_value: 'worker-pod' })
        end
      end

      private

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
