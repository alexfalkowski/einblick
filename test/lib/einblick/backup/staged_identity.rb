# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises the identity of a retained upload across retries.
    module World
      def capture_with_unreadable_future_marker
        reject_marker = -> { @floci.reject_request("#{@staged_snapshot_key}.sha256") }
        previous_capture = Time.now.utc - (2 * 86_400)
        with_verified_future_snapshot(2 * 86_400, previous_capture: previous_capture, on_followup: reject_marker) do |offset|
          inspect_scheduled_capture(offset)
        end
      end

      def observe_retry_after_clock_catches_up(state, operation)
        @previous_capture = Time.now.utc.floor - (2 * 86_400)
        marker_failure = operation == 'another marker read'
        disrupt = -> { marker_failure ? replace_staging : @floci.reject_upload }
        with_verified_future_snapshot(10, previous_capture: @previous_capture, on_followup: disrupt) do |offset|
          observe_followup_failure(offset, marker_failure ? 'snapshot staging directory changed since startup' : '(503)')
          observe_retry_after_loss(state, marker_failure)
        end
      end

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

      def change_remote_snapshot(state)
        key = @staged_snapshot_key
        case state
        when 'temporarily unreadable'
          @floci.reject_request("#{key}.sha256")
        when 'missing its file'
          @floci.delete(key)
        when 'incorrectly marked'
          @floci.seed("#{key}.sha256", @floci.marker_for(key, 'a different snapshot'))
        end
      end

      def observe_retry_after_loss(state, marker_failure)
        @floci.listing_observer = lambda do |requested_at|
          next if requested_at < @staged_capture_time || @retry_offset

          reject_other_marker if marker_failure
          change_remote_snapshot(state)
          @retry_offset = File.size('reports/server.log')
        end
        wait(timeout: 25).for { @retry_offset }.not_to be_nil
        wait_for_backup_log(@retry_offset, 'DuckDB backup failed')
        @retry_failure = local_backup_diagnostics('DuckDB backup failed').first
      end

      def reject_other_marker
        bytes = @floci.download(@staged_snapshot_key)
        key = seed_upload(Time.now.utc - 86_400, bytes)
        @floci.seed_marker(key, bytes)
        @floci.reject_request("#{key}.sha256")
      end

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
