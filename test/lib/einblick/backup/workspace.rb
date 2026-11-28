# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises workspace changes while the backed-up service is already running.
    module World
      def replace_staging_before_capture
        with_floci do
          @floci.hold_listing
          observe_backup('snapshot staging directory changed since startup') do
            wait_for { @floci.listing_waiting? }.to be(true)
            replace_staging
            @floci.restore
          end
          @snapshot_keys = @floci.keys
          @staged_snapshots = Dir.glob('snapshots/**/{*.duckdb,.working}', base: BACKUP_WORKSPACE)
        end
      end

      def recover_abandoned_capture
        with_floci do
          @floci.hold_listing
          observe_backup('DuckDB backup verified') do
            wait_for { @floci.listing_waiting? }.to be(true)
            create_abandoned_capture
            @floci.restore
          end
          inspect_snapshot
        end
      end

      def replace_staging_during_publication
        with_floci do
          @floci.hold_marker
          observe_backup('snapshot staging directory changed since startup') do
            replace_staging_during_marker_write
          end
          inspect_snapshot
        end
      end

      def publish_with_future_backup_present
        with_floci do
          future_keys = seed_backup(Time.now.utc + (2 * 86_400))
          run_snapshot
          inspect_snapshot(@floci.keys - future_keys)
        end
      end

      def verify_upload_with_unavailable_staging
        with_floci do
          # Schedule the next daily check during this scenario.
          old_pair = seed_backup(Time.now.utc - 86_400 + 12)
          run_snapshot { @interrupted_snapshot_keys = [replace_staging_with_committed_upload(old_pair.first)] }
          inspect_snapshot(@floci.keys - old_pair)
        end
      end

      private

      def create_abandoned_capture
        abandoned = File.join(staging_directory, '.working', 'abandoned')
        FileUtils.mkdir_p(abandoned, mode: 0o700)
        File.write(File.join(abandoned, 'snapshot.duckdb'), 'incomplete copy')
      end

      def with_abandoned_cleanup_denied
        create_abandoned_capture
        working = File.join(staging_directory, '.working')
        File.chmod(0o500, working)
        yield
      ensure
        File.chmod(0o700, working) if working && File.directory?(working)
      end

      def seed_upload(captured, bytes)
        key = "snapshots/v1/#{captured.strftime('%Y%m%dT%H%M%S.%9NZ')}-#{Digest::SHA256.hexdigest(bytes)}.duckdb"
        @floci.seed(key, bytes)
        key
      end

      def seed_backup(captured)
        bytes = File.binread(Einblick.config.duckdb.path)
        key = seed_upload(captured, bytes)
        marker = "#{key}.sha256"
        @floci.seed_marker(key, bytes)
        [key, marker]
      end

      def replace_staging_with_committed_upload(old_key)
        offset = File.size('reports/server.log')
        replace_staging
        key = seed_upload(Time.now.utc, @floci.download(old_key))
        wait_for_backup_log(offset, 'snapshot staging directory changed since startup')
        key
      end

      def observe_backup(message)
        offset = File.size('reports/server.log')
        with_server_config(backup_config_path) do
          yield
          wait_for_backup_log(offset, message)
        end
      end

      def staging_directory
        Dir.glob(File.join(BACKUP_WORKSPACE, 'snapshots', '*')).fetch(0)
      end

      def replace_staging
        directory = staging_directory
        File.rename(directory, File.join(BACKUP_WORKSPACE, 'original-staging'))
        FileUtils.mkdir_p(directory, mode: 0o700)
      end

      def replace_staging_during_marker_write
        wait_for { @floci.marker_waiting? }.to be(true)
        replace_staging
        @floci.restore
      end
    end
  end
end
