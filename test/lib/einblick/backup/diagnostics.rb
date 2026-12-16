# frozen_string_literal: true

module Einblick
  module Backup
    # Searches application diagnostics through the deployed log query API.
    module World
      def publish_snapshot_and_find_diagnostics
        with_config_file(backup_trace_config) do |path|
          with_mirrored_backup_diagnostics(path) do
            collect_mirrored_backup_diagnostics do
              export_ordinary_and_marked_logs
              @diagnostic_query = search_diagnostics
              @invalid_diagnostic_query = search_diagnostics('severity' => 'unsupported')
            end
            @backup_trace = site_client.open(wait_for_backup_trace, 'en')
          end
        end
      end

      def reject_export_and_find_diagnostics
        prepare_conflicting_log_export
        with_log_write_conflict do
          with_mirrored_backup_diagnostics do
            collect_mirrored_backup_diagnostics { export_ordinary_and_marked_logs }
          end
        end
      end

      def local_backup_diagnostics(message, output = @backup_log)
        records = output.each_line.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
        records.select { |fields| fields['component'] == 'backup' && fields['msg'] == message }
      end

      def searchable_diagnostic_attributes(message)
        @diagnostic_records.filter_map do |record|
          record.attributes.to_h { |attribute| [attribute.key, attribute.value.string_value] } if record.body.string_value == message
        end
      end

      private

      def backup_trace_config
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.fetch('telemetry')['tracer'] = YAML.safe_load_file(Startup.config_path).fetch('telemetry').fetch('tracer')
        config
      end

      def export_ordinary_and_marked_logs
        @ordinary_request_id = SecureRandom.uuid
        @self_export_request_id = SecureRandom.uuid
        @ordinary_export_response = export_telemetry('logs', @payload, metadata: { 'request-id' => @ordinary_request_id })
        metadata = { 'request-id' => @self_export_request_id, 'log-origin' => 'einblick' }
        @self_export_response = export_telemetry('logs', @payload, metadata: metadata)
      end

      def wait_for_backup_trace
        path = '/traces?service=einblick&operation=sql.duckdb.backup'
        link = nil
        wait(timeout: 25, delay: 1).for do
          page = site_client.open(path, 'en')
          link = Nokogiri::HTML5(page.body).at_css('.trace-row a.open-trace')&.[]('href')
        end.to be_a(String)
        link
      end

      def with_mirrored_backup_diagnostics(config_path = BACKUP_CONFIG, &)
        @query = { 'start_time' => query_time(@export_started_ns) }
        with_floci do
          @floci.hold_listing
          with_server_config(config_path, &)
        end
      end

      # Release publication after the requests so verification proves later OTLP delivery.
      def collect_mirrored_backup_diagnostics
        offset = File.size('reports/server.log')
        yield
        @floci.restore
        wait_for_backup_log(offset, 'DuckDB backup verified')
        wait(timeout: 25).for { diagnostic_messages }.to include('DuckDB backup verified')
        @backup_log = File.read('reports/server.log', nil, offset)
      end

      def search_diagnostics(overrides = {})
        query_logs({ 'service' => 'einblick', 'end_time' => Time.now.utc.iso8601(9) }.merge(overrides))
      end

      def diagnostic_messages
        response = search_diagnostics
        page = Einblick::V1::ListLogsResponse.decode_json(response.body)
        @diagnostic_records = page.logs.map(&:record)
        @backup_diagnostics = @diagnostic_records.map { |record| record.body.string_value }
      end
    end
  end
end
