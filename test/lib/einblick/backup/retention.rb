# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises expiration against successive verified backup contents.
    module World
      def prepare_expired_backup_logs
        @expired_event_time = (Time.now.to_i - 7200) * 1_000_000_000
        prepare_snapshot(event_time: @expired_event_time)
        @first_expired_times = log_query_records(@request).map(&:time_unix_nano)
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.fetch('queries')['retention'] = '1h'
        @backup_config_path = write_backup_config('retention', config)
      end

      def configure_expiration_batch_size(size)
        config = YAML.safe_load_file(backup_config_path)
        config.fetch('duckdb')['expiration_batch_size'] = size
        @backup_config_path = write_backup_config('expiration', config)
      end

      def resume_backup_across_retention
        with_interrupted_expiration_snapshot do
          inspect_failed_expiration_verification('remote object checksum verification failed')
          run_snapshot
          inspect_expiration_snapshots
        end
      end

      def resume_marked_backup_across_retention(compressor)
        with_interrupted_expiration_snapshot do
          @floci.seed_marker(@interrupted_snapshot_keys.fetch(0))
          inspect_failed_expiration_verification('DuckDB backup')
          run_snapshot(backup_config_with_compressor(compressor))
          @keys_after_marked_retry = @floci.keys
          @live_after_first_verification = checkpointed_live_times
        end
      end

      def recover_from_unreadable_expiration_snapshot
        with_interrupted_expiration_snapshot do
          key = @interrupted_snapshot_keys.fetch(0)
          File.chmod(0o000, File.join(staging_directory, File.basename(key)))
          run_snapshot
          @backup_log_after_skipping_expiration = @backup_log
          @staging_after_skipping_expiration = Dir.children(staging_directory)
          @live_after_skipping_expiration = checkpointed_live_times
          verify_next_expiration_snapshot(key, @floci.download(key))
        end
      end

      private

      def with_interrupted_expiration_snapshot
        with_floci do
          interrupt_snapshot_upload(event_time: @expired_event_time + 10)
          @late_expired_times = log_query_records(@request).map(&:time_unix_nano)
          @floci.restore
          yield
        end
      end

      def inspect_failed_expiration_verification(message)
        @floci.corrupt_verification
        run_snapshot(message: message)
        @backup_log_after_failed_verification = @backup_log
        @keys_after_failed_verification = @floci.keys
        @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
        @live_after_failed_verification = checkpointed_live_times
        @floci.restore
      end

      def export_logs_after_snapshot(event_time)
        request = representative_export('logs')
        log_query_records(request).each { |record| record.time_unix_nano = event_time }
        prepare_export('logs', request)
        response = export_telemetry('logs', @payload)
        expect(response.partial_success).to be_nil
      end

      def inspect_expiration_snapshots
        key = @floci.keys.find { |object| object.end_with?('.duckdb.zstd') }
        first_backup = @floci.download(key)
        @first_expiration_snapshot = retention_snapshot_times(unpack_snapshot(key, first_backup))
        @live_after_first_verification = checkpointed_live_times
        verify_next_expiration_snapshot(key, first_backup)
      end

      def verify_next_expiration_snapshot(key, bytes)
        previous = age_verified_snapshot(key, bytes)
        run_snapshot
        inspect_next_expiration(previous)
      end

      def inspect_next_expiration(previous)
        next_key = @floci.keys.find { |object| object.end_with?('.duckdb.zstd') && object != previous }
        @second_expiration_snapshot = retention_snapshot_times(unpack_snapshot(next_key))
        @live_after_second_verification = checkpointed_live_times
      end

      def age_verified_snapshot(key, bytes)
        previous = seed_upload(Time.now.utc - (2 * 86_400), bytes)
        @floci.seed_marker(previous, bytes)
        @floci.delete("#{key}.sha256")
        @floci.delete(key)
        previous
      end

      def retention_snapshot_times(bytes)
        read_snapshot_rows(bytes).map(&:last)
      end

      def checkpointed_live_times
        with_log_database do |connection|
          connection.query('CHECKPOINT')
          connection.query(Logs::World::CLIENT_LOGS_SQL, 0).to_a.map(&:last)
        end
      end
    end
  end
end
