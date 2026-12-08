# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises the identity of a retained upload across retries.
    module World
      def recover_after_transient_staged_read
        with_floci do
          prepare_committed_upload
          @floci.reject_request(@interrupted_snapshot_keys.fetch(0), once: true)
          run_snapshot(backup_breaker_config, message: 'DuckDB backup failed')
          @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
          inspect_snapshot
        end
      end

      def recover_after_corrupt_marker_download
        with_floci do
          prepare_committed_upload
          @floci.seed_marker(@interrupted_snapshot_keys.fetch(0))
          @floci.corrupt_verification(suffix: '.sha256')
          run_snapshot(message: 'remote object checksum verification failed')
          @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def reject_unmarked_replacement_after_restart
        with_floci do
          prepare_committed_upload
          key = @interrupted_snapshot_keys.fetch(0)
          replace_with_earlier_database(key)
          restart_after_rejecting_unmarked_upload
          @preserved_snapshot = @floci.download(key)
          @rejected_upload_unmarked = !@floci.keys.include?("#{key}.sha256")
          inspect_snapshot(@floci.keys - [key])
        end
      end

      private

      def replace_with_earlier_database(key)
        path = File.join(BACKUP_WORKSPACE, 'earlier.duckdb')
        File.binwrite(path, unpack_snapshot(key))
        DuckDB::Database.open(path) do |database|
          database.connect { |connection| connection.query('DELETE FROM logs') }
        end
        @replacement_snapshot = Zstd.compress(File.binread(path))
        @floci.delete(key)
        @floci.seed(key, @replacement_snapshot)
      ensure
        FileUtils.rm_f(path)
      end

      def restart_after_rejecting_unmarked_upload
        refresh_expected_snapshot_rows
        @floci.reject_listing
        run_snapshot(message: 'DuckDB backup failed')
        @discarded_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
        @floci.restore
        run_snapshot
      end
    end
  end
end
