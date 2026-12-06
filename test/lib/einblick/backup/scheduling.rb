# frozen_string_literal: true

module Einblick
  module Backup
    # Observes staged recovery and the next scheduled capture in the same service run.
    module World
      def recover_overdue_snapshot
        with_floci do
          stage_snapshot_with_clock_offset(-2 * 86_400)
          run_snapshot(message: 'DuckDB backup failed') do
            offset = File.size('reports/server.log')
            @floci.restore
            wait_for_backup_log(offset, 'DuckDB backup verified', timeout: 90)
            inspect_scheduled_capture
          end
        end
      end

      def recover_future_staged_snapshot(seconds)
        with_verified_future_snapshot(seconds) do |started|
          inspect_scheduled_capture
          @fresh_capture_window = started..Time.now
          timestamp = File.basename(@snapshot_key).split('-').first
          @fresh_capture_time = Time.strptime(timestamp, '%Y%m%dT%H%M%S.%N%z')
        end
      end

      def observe_failed_followup_listing
        with_verified_future_snapshot(2 * 86_400) do
          @staged_verification_log = @backup_log
          offset = File.size('reports/server.log')
          @floci.reject_listing
          wait_for_backup_log(offset, 'DuckDB backup failed', timeout: 90)
        end
      end

      private

      def snapshot_key(captured, checksum)
        "snapshots/v1/#{captured.strftime('%Y%m%dT%H%M%S.%9NZ')}-#{checksum}.duckdb"
      end

      def with_verified_future_snapshot(seconds)
        with_floci do
          stage_snapshot_with_clock_offset(seconds)
          @floci.restore
          started = Time.now
          run_snapshot { yield started }
        end
      end

      def stage_snapshot_with_clock_offset(seconds)
        @floci.reject_upload
        run_snapshot(message: 'DuckDB backup failed')
        directory = staging_directory
        path = Dir.glob(File.join(directory, '*.duckdb')).fetch(0)
        @staged_capture_time = Time.now.utc.floor + seconds
        @staged_snapshot_key = snapshot_key(@staged_capture_time, Digest::SHA256.file(path).hexdigest)
        File.rename(path, File.join(directory, File.basename(@staged_snapshot_key)))
      end

      def inspect_scheduled_capture
        @staged_verification_log = @backup_log
        @resumed_snapshot_keys = @floci.keys
        wait_for_backup_log(File.size('reports/server.log'), 'DuckDB backup verified', timeout: 90)
        inspect_snapshot(@floci.keys - @resumed_snapshot_keys)
      end
    end
  end
end
