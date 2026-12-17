# frozen_string_literal: true

module Einblick
  module Traces
    # Recovers trace and log-only snapshots through the existing Floci harness.
    module World
      LOG_ONLY_SCHEMA = <<~SQL
        DROP TABLE events;
        DROP TABLE metric_points;
        DROP TABLE metric_descriptors;
        DROP TABLE metric_scopes;
        DROP TABLE metric_resources;
        DROP SEQUENCE metric_row_id;
        DROP TABLE spans;
        DROP TABLE trace_scopes;
        DROP TABLE trace_resources;
        DROP SEQUENCE trace_row_id;
        DELETE FROM goose_db_version WHERE version > 1;
      SQL

      def prepare_trace_snapshot
        prepare_expired_backup_logs
        export_expired_trace
      end

      def verify_backup_with_late_trace
        captured = @request
        with_floci do
          with_interrupted_snapshot_upload { export_expired_trace }
          @floci.restore
          run_snapshot
          with_log_database do |connection|
            @captured_spans_after_backup = stored_spans(connection, captured)
            @late_spans_after_backup = stored_spans(connection)
          end
        end
      end

      def restore_trace_snapshot
        with_floci do
          run_snapshot
          with_log_database { |connection| @live_spans_after_backup = stored_spans(connection) }
          with_server_config(@restore_config) { @response = export_telemetry('traces', @payload) }
          DuckDB::Database.open(@restore_path) do |database|
            database.connect { |connection| @stored_spans = stored_spans(connection) }
          end
        end
      end

      def query_trace_after_restore
        with_floci do
          run_snapshot
          with_server_config(@restore_config) { lookup_retained_trace }
        end
      end

      def restore_log_only_snapshot
        with_floci do
          publish_restore_fixture
          replace_restore_snapshot(modify_snapshot(LOG_ONLY_SCHEMA), Time.now.utc)
          start_restored_service
        end
      end

      private

      def export_expired_trace
        request = representative_export('traces')
        spans = trace_spans(request)
        shift = @expired_event_time - spans.first.start_time_unix_nano
        spans.each { |span| shift_span_times(span, shift) }
        prepare_export('traces', request)
        expect(export_telemetry('traces', @payload).partial_success).to be_nil
        @trace_acknowledged_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
      end
    end
  end
end
