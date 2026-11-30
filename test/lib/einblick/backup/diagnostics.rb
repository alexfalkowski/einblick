# frozen_string_literal: true

module Einblick
  module Backup
    # Searches application diagnostics through the deployed log query API.
    module World
      def publish_snapshot_and_find_diagnostics
        with_mirrored_backup_diagnostics do
          @mirrored_export_response = export_telemetry('logs', @payload)
          @diagnostic_query = search_diagnostics
          @invalid_diagnostic_query = search_diagnostics('severity' => 'unsupported')
        end
      end

      def reject_export_and_find_diagnostics
        prepare_conflicting_log_export
        @rejected_request_id = SecureRandom.uuid
        with_log_write_conflict do
          with_mirrored_backup_diagnostics do
            @mirrored_export_response = export_telemetry('logs', @payload, metadata: { 'request-id' => @rejected_request_id })
          end
        end
      end

      private

      def with_mirrored_backup_diagnostics(&)
        @query = { 'start_time' => query_time(@export_started_ns) }
        with_floci do
          @floci.hold_listing
          with_server_config(mirrored_backup_config) { collect_mirrored_backup_diagnostics(&) }
        end
      end

      # Release publication after the requests so verification proves later OTLP delivery.
      def collect_mirrored_backup_diagnostics
        offset = File.size('reports/server.log')
        yield
        @floci.restore
        wait_for_backup_log(offset, 'DuckDB backup verified')
        wait(timeout: 25).for { diagnostic_messages }.to include('DuckDB backup verified')
      end

      def mirrored_backup_config
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.fetch('telemetry')['logger'] = {
          'kind' => 'otlp', 'protocol' => 'grpc', 'endpoint' => 'localhost:12000', 'export_timeout' => '1s'
        }
        write_backup_config('mirrored-logs', config)
      end

      def search_diagnostics(overrides = {})
        query_logs({ 'service' => 'einblick', 'end_time' => Time.now.utc.iso8601(9) }.merge(overrides))
      end

      def diagnostic_messages
        response = search_diagnostics
        page = Einblick::V1::ListLogsResponse.decode_json(response.body)
        @backup_diagnostics = page.logs.map { |log| log.record.body.string_value }
      end
    end
  end
end
