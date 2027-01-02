# frozen_string_literal: true

module Einblick
  module Logs
    # Export preparation shares the storage scenarios' existing World and client.
    module World
      EINBLICK_RESOURCE_IDS_SQL = <<~SQL
        SELECT id FROM log_resources WHERE json_contains(content->'$.resource.attributes',
          '{"key":"service.name","value":{"stringValue":"einblick"}}')
      SQL

      CLIENT_LOGS_SQL = <<~SQL.freeze
        SELECT r.content::VARCHAR, s.content::VARCHAR, l.content::VARCHAR,
               l.timestamp_ns, l.observed_timestamp_ns, l.received_timestamp_ns, l.event_timestamp_ns
        FROM logs l
        JOIN log_scopes s ON s.id = l.scope_id
        JOIN log_resources r ON r.id = s.resource_id
        WHERE l.received_timestamp_ns >= ?
          AND r.id NOT IN (#{EINBLICK_RESOURCE_IDS_SQL})
        ORDER BY l.id
      SQL

      def prepare_queryable_log_export
        @export_marker = SecureRandom.uuid
        request = representative_export('logs', marker: @export_marker)
        resource = request.resource_logs.first
        records = resource.scope_logs.first.log_records
        yield records if block_given?
        set_export_query(resource, records)
        prepare_export('logs', request)
      end

      def read_export_after_restart(mode, copies: 1)
        records = log_query_records(@request)
        receipt_window = @export_started_ns..Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        @query_receipt_windows = records.to_h { |record| [record, receipt_window] }
        @expected_query_records = records.reverse.flat_map { |record| [record] * copies }
        @query_record_count = @expected_query_records.size
        restart_server(mode)
        collect_log_pages(next_log_query_page('', page_size: 0), page_size: 0)
      end

      def prepare_log_export_on_empty_database(event_time: nil)
        path = Einblick.config.duckdb.path
        stop_server
        FileUtils.rm_f([path, "#{path}.wal"])
        export_representative_logs(event_time: event_time)
        expect(@response).to be_a(Einblick::OTLP.response_type('logs')).and have_attributes(partial_success: nil)
      end

      def prepare_record_free_log_export(context)
        request = Einblick::OTLP.request_type('logs').new
        request = request.class.decode_json(File.read('fixtures/log_empty_contexts.json')) if context == 'resource and scope context'
        capture_log_storage_before_export
        prepare_export('logs', request)
      end

      def prepare_conflicting_log_export
        request = Einblick::OTLP.request_type('logs').decode_json(File.read('fixtures/log_write_conflict.json'))
        now = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        log_query_records(request).each { |record| record.time_unix_nano += now }
        prepare_export('logs', request)
      end

      def prepare_log_times(timestamps)
        request = representative_export('logs')
        records = timestamps.map do |row|
          Opentelemetry::Proto::Logs::V1::LogRecord.new(
            time_unix_nano: Integer(row.fetch('timestamp')), observed_time_unix_nano: Integer(row.fetch('observed'))
          )
        end
        request.resource_logs.first.scope_logs.first.log_records.replace(records)
        prepare_export('logs', request)
      end

      def prepare_log_bodies
        request = representative_export('logs')
        bodies = Einblick::OTLP.request_type('logs').decode_json(File.read('fixtures/log_body_types.json'))
        request.resource_logs.concat(bodies.resource_logs.to_a)
        capture_log_storage_before_export
        prepare_export('logs', request)
      end

      private

      # Let startup expire old timestamps from earlier scenarios before counting rows.
      def capture_log_storage_before_export
        Startup.ensure_running
        with_log_database { |connection| @storage_snapshot_before = client_storage_data(connection) }
      end

      def set_export_query(resource, records)
        service = "ingestion-#{@export_marker}"
        resource.resource.attributes.find { |attr| attr.key == 'service.name' }.value.string_value = service
        records.each_with_index { |record, index| record.time_unix_nano = QUERY_TIME + index }
        @query = { 'service' => service, 'start_time' => query_time(QUERY_TIME), 'end_time' => query_time(QUERY_TIME + records.size) }
      end

      # Exclude only rows owned by the service's log exporter so orphaned client
      # resources, scopes and records remain visible to the atomicity checks.
      def client_storage_data(connection)
        resource_ids = EINBLICK_RESOURCE_IDS_SQL
        scope_ids = "SELECT id FROM log_scopes WHERE resource_id IN (#{resource_ids})"
        {
          'logs' => connection.query("SELECT * FROM logs WHERE scope_id NOT IN (#{scope_ids}) ORDER BY id").to_a,
          'log_scopes' => connection.query("SELECT * FROM log_scopes WHERE resource_id NOT IN (#{resource_ids}) ORDER BY id").to_a,
          'log_resources' => connection.query("SELECT * FROM log_resources WHERE id NOT IN (#{resource_ids}) ORDER BY id").to_a
        }
      end

      def export_representative_logs(event_time:)
        request = representative_export('logs')
        # Distinct timestamps keep these rows valid under the failure fixture's index.
        request.resource_logs.first.scope_logs.first.log_records.each_with_index do |record, index|
          record.time_unix_nano = (event_time || record.time_unix_nano) + index
        end
        prepare_export('logs', request)
        @response = export_telemetry('logs', @payload)
      end
    end
  end
end
