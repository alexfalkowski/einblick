# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises retry after the object store commits the database before its marker.
    module World
      def reconcile_after_staging_loss
        with_floci do
          prepare_committed_upload(staging: 'lost')
          older_pair = seed_backup(Time.now.utc - 86_400)
          @floci.reject_request(older_pair.last)
          run_snapshot
          inspect_snapshot(@floci.keys - older_pair)
        end
      end

      def reconcile_upload_with_damaged_staging
        with_floci do
          interrupt_snapshot_upload
          damage_staged_snapshot
          @floci.restore
          @floci.reject_listing
          run_snapshot(message: 'DuckDB backup failed')
          inspect_snapshot
        end
      end

      def recover_after_staged_cleanup_fails
        with_floci do
          prepare_committed_upload
          older = @interrupted_snapshot_keys.fetch(0)
          newer = seed_upload(Time.now.utc, @floci.download(older))
          @floci.hold_marker
          observe_backup('snapshot staging directory changed since startup') { replace_staging_during_marker_write }
          @interrupted_snapshot_keys = [newer]
          inspect_snapshot(@floci.keys - [older, "#{older}.sha256"])
        end
      end

      def replace_corrupt_committed_upload
        with_floci do
          prepare_committed_upload(staging: 'lost')
          corrupt_uploaded_snapshot
          refresh_expected_snapshot_rows
          run_snapshot
          @corrupt_snapshot_remains = @floci.download(@corrupt_snapshot_key) == @corrupt_snapshot_bytes
          @corrupt_snapshot_marked = @floci.keys.include?("#{@corrupt_snapshot_key}.sha256")
          inspect_snapshot(@floci.keys - [@corrupt_snapshot_key])
        end
      end

      def recover_older_upload_when_newest_is_unreadable
        with_floci do
          prepare_committed_upload(staging: 'lost')
          older = @interrupted_snapshot_keys.fetch(0)
          newer = seed_upload(Time.now.utc, @floci.download(older))
          @floci.reject_request(newer)
          run_snapshot(message: 'DuckDB backup failed')
          inspect_snapshot(@floci.keys - [newer])
        end
      end

      def replace_backup_with_corrupt_marker(staging)
        with_floci do
          prepare_committed_upload(staging: staging)
          key = @interrupted_snapshot_keys.fetch(0)
          @corrupt_pair = corrupt_snapshot_marker(key)
          refresh_expected_snapshot_rows
          run_snapshot
          @preserved_pair = download_snapshot_pair(key)
          inspect_snapshot(@floci.keys - @corrupt_pair.keys)
        end
      end

      private

      def interrupt_snapshot_upload
        with_interrupted_snapshot_upload { export_logs_after_snapshot(Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)) }
      end

      def export_logs_after_snapshot(event_time)
        request = representative_export('logs')
        log_query_records(request).each { |record| record.time_unix_nano = event_time }
        prepare_export('logs', request)
        response = export_telemetry('logs', @payload)
        expect(response.partial_success).to be_nil
      end

      def prepare_committed_upload(staging: 'retained')
        interrupt_snapshot_upload
        FileUtils.rm_rf(File.join(BACKUP_WORKSPACE, 'snapshots')) if staging == 'lost'
        @floci.restore
      end

      def download_snapshot_pair(key)
        [key, "#{key}.sha256"].to_h { |object| [object, @floci.download(object)] }
      end

      def corrupt_snapshot_marker(key)
        @floci.seed("#{key}.sha256", @floci.marker_for(key, 'a different snapshot'))
        @floci.reject_request(key)
        download_snapshot_pair(key)
      end

      def refresh_expected_snapshot_rows
        with_log_database { |connection| @stored_logs = connection.query(Logs::World::CLIENT_LOGS_SQL, 0).to_a }
        expect(@stored_logs).not_to be_empty
      end

      def corrupt_uploaded_snapshot
        @corrupt_snapshot_key = @interrupted_snapshot_keys.fetch(0)
        @corrupt_snapshot_bytes = @floci.download(@corrupt_snapshot_key)
        checksum = Digest::SHA256.hexdigest(@corrupt_snapshot_bytes)
        @corrupt_snapshot_bytes.setbyte(0, @corrupt_snapshot_bytes.getbyte(0) ^ 1)
        @floci.delete(@corrupt_snapshot_key)
        @floci.seed(@corrupt_snapshot_key, @corrupt_snapshot_bytes, checksum: checksum)
      end
    end
  end
end
