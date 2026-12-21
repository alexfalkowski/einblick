# frozen_string_literal: true

module Einblick
  module Metrics
    # Checks restored and expired points through the existing Floci harness.
    module World
      def prepare_metric_snapshot
        prepare_snapshot
        prepare_restore_volume
        prepare_metric_replay
      end

      def restore_metric_points
        with_floci do
          run_snapshot
          with_server_config(@restore_config) { replay_restored_metric_points }
          DuckDB::Database.open(@restore_path) do |database|
            database.connect { |connection| @stored_points = stored_metric_points(connection) }
          end
        end
        @metric_inspected_ns = @original_metric_acknowledged_ns
      end

      def prepare_expired_metric_points
        prepare_expired_backup_logs
        prepare_metric_export
        shift_metric_points(@request, @expired_event_time)
        prepare_export('metrics', @request)
        @original_response = export_telemetry('metrics', @payload)
      end

      def publish_and_expire_metrics
        with_floci do
          run_snapshot
          with_log_database { |connection| @points_after_expiration = stored_metric_points(connection) }
          @response = export_telemetry('metrics', @payload)
          inspect_metric_storage
        end
      end

      def publish_shared_metric_headers
        prepare_metric_fixture(@request)
        @response = send_metric_export(@request)
        with_log_database { |connection| @headers_before_expiration = metric_header_counts(connection) }
        with_floci { run_snapshot }
        inspect_metric_storage
      end

      def verify_backup_with_late_metrics
        captured = @export_marker
        with_floci do
          with_interrupted_snapshot_upload { export_late_expired_metrics }
          @floci.restore
          run_snapshot
          with_log_database do |connection|
            @captured_points = stored_metric_points(connection, captured)
            @stored_points = stored_metric_points(connection)
          end
        end
      end

      private

      def export_late_expired_metrics
        prepare_metric_export
        shift_metric_points(@request, @expired_event_time + 1)
        @response = send_metric_export(@request)
        @metric_inspected_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
      end

      def replay_restored_metric_points
        @response = export_telemetry('metrics', @payload)
        read_restored_goroutine_series
      end
    end
  end
end
