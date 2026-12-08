# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises snapshot recovery after failures at the filesystem and object store.
    module World
      def replace_damaged_snapshot
        with_floci do
          @floci.reject_upload
          run_snapshot(message: 'DuckDB backup failed')
          @invalid_snapshot_key = @floci.rejected_key
          damage_staged_snapshot
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def search_logs_during_backup_outage
        with_floci do
          @floci.reject_requests
          first, last = log_query_records(@request).map(&:time_unix_nano).minmax
          @query = { 'start_time' => query_time(first), 'end_time' => query_time(last + 1) }
          run_snapshot(message: 'DuckDB backup failed') do
            @backup_query_response = query_logs
            @backup_site_response = investigate_logs('full', 'en')
          end
        end
      end

      def recover_failed_verification
        with_floci do
          @floci.corrupt_verification
          2.times { run_snapshot(message: 'remote object checksum verification failed') }
          @interrupted_snapshot_keys = @floci.keys
          @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def replace_missing_snapshot
        with_floci do
          run_snapshot
          @missing_snapshot_key = @floci.keys.find { |key| key.end_with?('.duckdb.zstd') }
          @floci.delete(@missing_snapshot_key)
          run_snapshot
          inspect_snapshot(@floci.keys - ["#{@missing_snapshot_key}.sha256"])
        end
      end

      def export_with_unusable_staging
        FileUtils.touch(File.join(BACKUP_WORKSPACE, 'snapshots'))
        with_floci do
          run_snapshot(message: 'DuckDB backup failed') do
            prepare_export('logs', representative_export('logs'))
            @response = export_telemetry('logs', @payload)
          end
          @snapshot_keys = @floci.keys
        end
      end

      def start_with_retired_backups
        with_floci do
          run_snapshot(@restore_config, before_start: method(:seed_retired_backups))
          @restored_rows = restored_rows
          inspect_snapshot
        end
      end

      private

      def seed_retired_backups
        database = File.binread(Einblick.config.duckdb.path)
        { '.duckdb' => database, '.duckdb.zst' => Zstd.compress(database) }.each do |suffix, bytes|
          key = snapshot_key(Time.now.utc, Digest::SHA256.hexdigest(bytes), suffix)
          @floci.seed(key, bytes)
          @floci.seed_marker(key, bytes)
        end
      end

      def damage_staged_snapshot
        path = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE).fetch(0)
        File.truncate(File.join(BACKUP_WORKSPACE, path), 1)
      end
    end
  end
end
