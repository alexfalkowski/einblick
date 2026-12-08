# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises object changes while a committed upload is being verified.
    module World
      def replace_upload_expiring_during_recovery(object)
        with_floci do
          prepare_committed_upload(staging: 'lost')
          @missing_snapshot_key = @interrupted_snapshot_keys.fetch(0)
          key = @missing_snapshot_key
          change_during_verification(key, object) { @floci.delete(key) }
          refresh_expected_snapshot_rows
          run_snapshot
          inspect_snapshot(@floci.keys - ["#{key}.sha256"])
        end
      end

      def replace_upload_changed_during_recovery(object)
        with_floci do
          prepare_committed_upload(staging: 'lost')
          key = @interrupted_snapshot_keys.fetch(0)
          replace_object_during_verification(key, object)
          refresh_expected_snapshot_rows
          run_snapshot
          @preserved_snapshot = @floci.download(key)
          inspect_snapshot(@floci.keys - [key, "#{key}.sha256"])
        end
      end

      def reject_replaced_staged_backup_after_restart
        with_floci do
          prepare_committed_upload
          key = @interrupted_snapshot_keys.fetch(0)
          replace_object_during_verification(key, 'existing marker')
          refresh_expected_snapshot_rows
          restart_after_fresh_pair_expires(key)
          @preserved_snapshot = @floci.download(key)
          inspect_snapshot(@floci.keys - [key, "#{key}.sha256"])
        end
      end

      def recover_after_unreadable_staged_retry
        with_floci do
          prepare_committed_upload
          older = @interrupted_snapshot_keys.fetch(0)
          newer = seed_recovery_with_unreadable_marker(older)
          run_snapshot(backup_breaker_config, message: 'DuckDB backup failed')
          @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
          @interrupted_snapshot_keys = [newer]
          inspect_snapshot(@floci.keys - [older, "#{older}.sha256"])
        end
      end

      def recover_after_abandoned_cleanup_fails
        with_floci do
          prepare_committed_upload
          FileUtils.rm(Dir.glob(File.join(staging_directory, '*.duckdb.zstd')))
          with_abandoned_cleanup_denied { run_snapshot(message: 'permission denied') }
          inspect_snapshot
        end
      end

      private

      def backup_breaker_config
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.dig('backup', 'r2', 'client')['breaker'] = { 'consecutive_failures' => 1 }
        write_backup_config('breaker', config)
      end

      def seed_recovery_with_unreadable_marker(older)
        bytes = @floci.download(older)
        marker = "#{older}.sha256"
        @floci.seed_marker(older, bytes)
        @floci.reject_request(marker)
        captured = Time.now.utc
        newer = seed_upload(captured, bytes)
        @newer_capture_time = captured.iso8601(9).sub(/0+Z\z/, 'Z').sub('.Z', 'Z')
        newer
      end

      def restart_after_fresh_pair_expires(rejected_key)
        run_snapshot
        @first_replacement = inspect_replacement_pair(rejected_key)
        @first_replacement.fetch(:keys).each { |object| @floci.delete(object) }
        run_snapshot
      end

      def inspect_replacement_pair(rejected_key)
        inspect_snapshot(@floci.keys - [rejected_key, "#{rejected_key}.sha256"])
        { keys: @snapshot_keys, key: @snapshot_key, rows: @snapshot_rows,
          marker: @snapshot_marker, expected_marker: @expected_snapshot_marker }
      end

      def replace_object_during_verification(key, object)
        bytes = @floci.download(key)
        checksum = Digest::SHA256.hexdigest(bytes)
        @replacement_snapshot = "#{bytes}replacement bytes"
        change_during_verification(key, object) do
          @floci.delete(key)
          @floci.seed(key, @replacement_snapshot, checksum: checksum)
        end
      end

      def change_during_verification(key, object, &)
        marker = "#{key}.sha256"
        @floci.seed_marker(key) if object == 'existing marker'
        @floci.before_download(object == 'database' ? key : marker, &)
      end
    end
  end
end
