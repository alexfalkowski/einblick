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

      def export_expired_gauge_readings(count)
        prepare_expired_backup_logs
        expect(send_metric_export(expired_gauge_export(count))).to have_attributes(partial_success: nil)
      end

      def publish_and_expire_metrics
        with_floci do
          run_snapshot
          with_log_database { |connection| @points_after_expiration = stored_metric_points(connection) }
        end
        @response = export_telemetry('metrics', @payload)
        inspect_metric_storage
      end

      def verify_backup_with_late_metrics
        captured = @export_marker
        with_floci do
          with_interrupted_snapshot_upload { export_late_expired_metrics }
          @floci.restore
          run_snapshot { |offset| @expiration_diagnostics = local_diagnostics(offset) }
          with_log_database do |connection|
            @captured_points = stored_metric_points(connection, captured)
            @stored_points = stored_metric_points(connection)
          end
        end
      end

      def expire_metrics_with_referenced_resource
        with_held_metric_resource do
          with_floci do
            run_snapshot { |offset| @expiration_diagnostics = local_diagnostics(offset) }
          end
        end
      end

      private

      def with_held_metric_resource
        with_stopped_server do
          hold_metric_resource
          yield
        ensure
          with_log_database do |connection|
            connection.query('DROP TABLE IF EXISTS held_resources')
            @points_after_expiration = stored_metric_points(connection)
          end
        end
      end

      def expired_gauge_export(count)
        prepare_metric_export
        scopes = @request.resource_metrics.first.scope_metrics
        scopes.replace([scopes.first])
        type = Opentelemetry::Proto::Metrics::V1::NumberDataPoint
        readings = Array.new(count) { |i| type.new(time_unix_nano: @expired_event_time + i, as_int: i) }
        scopes.first.metrics.first.gauge.data_points.replace(readings)
        @request
      end

      # Only the batch removing the export's last point tries to delete its shared resource.
      def hold_metric_resource
        with_log_database do |connection|
          connection.query('CREATE TABLE held_resources (resource_id BIGINT REFERENCES metric_resources(id))')
          connection.query(<<~SQL, @export_marker)
            INSERT INTO held_resources
            SELECT id FROM metric_resources WHERE json_contains(content, to_json(?::VARCHAR))
          SQL
        end
      end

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
