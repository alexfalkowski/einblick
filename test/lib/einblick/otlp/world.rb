# frozen_string_literal: true

module Einblick
  module OTLP
    # Request setup and actions shared by the telemetry feature scenarios.
    module World
      # Gives each synthetic fixture a fresh request marker for payload assertions.
      def representative_export(signal, marker: SecureRandom.uuid)
        fixture = File.read("fixtures/#{signal}.json").gsub('fixture-request', marker)
        request = Einblick::OTLP.request_type(signal).decode_json(fixture)
        shift_log_fixture_times(request) if signal == 'logs'
        prepare_metric_fixture(request) if signal == 'metrics'
        prepare_trace_fixture(request) if signal == 'traces'
        request
      end

      def prepare_representative_export(signal)
        @export_marker = SecureRandom.uuid
        prepare_export(signal, representative_export(signal, marker: @export_marker))
      end

      # Captures the expected request and the start of its server output.
      def prepare_export(signal, request)
        @signal = signal
        @request = request
        @payload = request.class.encode(request)
        @receipt_offset = File.size('reports/server.log')
        @export_started_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
      end

      # Returns the response or gRPC failure for scenario assertions.
      def export_telemetry(signal, payload, **)
        Startup.ensure_running
        Einblick::OTLP.export(signal, payload, **)
      rescue GRPC::BadStatus => e
        e
      end

      # Use the same test subject for authenticated gRPC queries and exports.
      def with_grpc_auth(permission: nil, &)
        config = Startup.server_config
        transport = config.fetch('transport')
        transport.fetch('grpc')['token'] = transport.dig('http', 'token')
        transport.fetch('access')['policy'] = "p, service:test, #{permission}" if permission
        with_config_file(config) { |path| with_server_config(path, &) }
      end

      def export_with_grpc_auth(metadata: {}, permission: nil)
        with_grpc_auth(permission:) { @response = export_telemetry(@signal, @payload, metadata:) }
      end

      def local_diagnostics(offset)
        File.read('reports/server.log', nil, offset).each_line.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
      end
    end
  end
end
