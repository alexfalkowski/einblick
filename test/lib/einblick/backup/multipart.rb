# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises multipart publication and cleanup after interrupted transfers.
    module World
      def prepare_multipart_snapshot
        prepare_snapshot
        path = File.join(BACKUP_WORKSPACE, 'multipart.duckdb')
        with_log_database do |connection|
          connection.query('CHECKPOINT')
          FileUtils.cp(Einblick.config.duckdb.path, path)
        end
        add_multipart_payload(path)
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.fetch('duckdb').merge!('path' => path, 'memory_limit' => '256MiB')
        @backup_config_path = write_backup_config('multipart', config)
      end

      def stop_and_retry_multipart_upload(reject_abort: false)
        configure_abort_retry if reject_abort
        with_floci do
          stop_during_multipart_upload(reject_abort: reject_abort)
          @uploads_after_stop = @floci.multipart_uploads
          @objects_after_stop = @floci.keys
          @retained_staging = Dir.glob('snapshots/**/*.duckdb.zstd', base: BACKUP_WORKSPACE)
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      private

      def configure_abort_retry
        config = YAML.safe_load_file(backup_config_path)
        config.dig('backup', 'r2', 'client')['retry'] = { 'attempts' => 2 }
        @backup_config_path = write_backup_config('multipart-retry', config)
      end

      def stop_during_multipart_upload(reject_abort:)
        @floci.hold_parts
        with_server_config(backup_config_path) do
          wait(timeout: 25).for { @floci.part_waiting? }.to be(true)
          @uploads_before_stop = @floci.multipart_uploads
          if reject_abort
            key, = @uploads_before_stop.fetch(0)
            @floci.reject_request(key, method: 'DELETE', once: true)
          end
        end
      end

      def add_multipart_payload(path)
        random = Random.new(1)
        DuckDB::Database.open(path) do |database|
          database.connect do |connection|
            connection.query('CREATE TABLE snapshot_payload (content BLOB)')
            # Incompressible bytes keep the copy above the S3 client's multipart threshold.
            68.times { connection.query('INSERT INTO snapshot_payload VALUES (unhex(?))', random.bytes(1024 * 1024).unpack1('H*')) }
          end
        end
      end
    end
  end
end
