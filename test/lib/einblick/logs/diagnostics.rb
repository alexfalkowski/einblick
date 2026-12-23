# frozen_string_literal: true

module Einblick
  module Logs
    # Compare the same requests on stdout and through the log query API.
    module World
      def collect_request_diagnostics
        with_config_file(sampling_config) do |path|
          with_server_config(path) do
            exercise_request_sampling
            # The failure summary follows the other requests in the OTLP batch queue.
            wait(timeout: 25).for { searchable_messages.fetch(@failed_query_id, []) }.to include('http: einblick.v1.Service/ListLogs')
            @local_messages = local_request_messages
          end
        end
      end

      private

      def sampling_config
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('telemetry').fetch('logger')['level'] = 'info'
        # Honor incoming sampling decisions and leave polling requests unsampled.
        config.fetch('telemetry').fetch('tracer')['sampler'] = { 'kind' => 'ratio', 'ratio' => 0.0 }
        config
      end

      def exercise_request_sampling
        @unsampled_export_id = export_with_sampling('00')
        @sampled_export_id = export_with_sampling('01')
        @self_export_request_id = export_with_sampling('01', 'log-origin' => 'einblick')
        @unsampled_query_id = query_with_sampling('00')
        @sampled_query_id = query_with_sampling('01')
        @failed_query_id = query_with_sampling('00', { 'severity' => 'unsupported' }, status: 400)
      end

      def export_with_sampling(flags, headers = {})
        id = SecureRandom.uuid
        metadata = headers.merge('traceparent' => trace_parent(flags), 'request-id' => id)
        expect(export_telemetry('logs', @payload, metadata: metadata)).to be_a(Einblick::OTLP.response_type('logs'))
        id
      end

      def query_with_sampling(flags, overrides = {}, status: 200)
        client = QueryClient.new('http://localhost:11000')
        response = client.query('ListLogs', @query.merge(overrides), QUERY_AUTH.merge(traceparent: trace_parent(flags)))
        expect(response.code).to eq(status)
        response.headers.fetch(:request_id)
      end

      def trace_parent(flags)
        "00-#{SecureRandom.hex(16)}-#{SecureRandom.hex(8)}-#{flags}"
      end

      def local_request_messages
        requests = local_diagnostics(@receipt_offset).group_by { |fields| fields['request_id'] }
        requests.transform_values { |records| records.map { |record| record.fetch('msg') } }
      end

      def search_diagnostics(overrides = {})
        filters = { 'service' => 'einblick', 'start_time' => query_time(@export_started_ns), 'end_time' => Time.now.utc.iso8601(9) }
        HTTP.new('http://localhost:11000').list(filters.merge(overrides))
      end

      def diagnostic_records
        page = Einblick::V1::ListLogsResponse.decode_json(search_diagnostics.body)
        page.logs.map(&:record)
      end

      def searchable_messages
        requests = diagnostic_records.group_by do |record|
          record.attributes.find { |field| field.key == 'request_id' }&.value&.string_value
        end
        @searchable_messages = requests.transform_values { |records| records.map { |record| record.body.string_value } }
      end
    end
  end
end
