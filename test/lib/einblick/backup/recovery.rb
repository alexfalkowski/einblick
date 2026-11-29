# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises snapshot recovery after failures at the filesystem and object store.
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

      def stop_and_retry_multipart_upload
        with_floci do
          stop_during_multipart_upload
          @uploads_after_stop = @floci.multipart_uploads
          @objects_after_stop = @floci.keys
          @retained_staging = Dir.glob('snapshots/**/*.duckdb', base: BACKUP_WORKSPACE)
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def recover_failed_verification
        with_floci do
          @floci.corrupt_verification
          2.times { run_snapshot(message: 'remote object checksum verification failed') }
          @interrupted_snapshot_keys = @floci.keys
          @retained_staging = Dir.glob('snapshots/**/*.duckdb', base: BACKUP_WORKSPACE)
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def replace_missing_snapshot
        with_floci do
          run_snapshot
          @missing_snapshot_key = @floci.keys.find { |key| key.end_with?('.duckdb') }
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

      private

      def stop_during_multipart_upload
        @floci.hold_parts
        with_server_config(backup_config_path) do
          wait(timeout: 25).for { @floci.part_waiting? }.to be(true)
          @uploads_before_stop = @floci.multipart_uploads
        end
      end

      def damage_staged_snapshot
        path = Dir.glob('snapshots/**/*.duckdb', base: BACKUP_WORKSPACE).fetch(0)
        File.truncate(File.join(BACKUP_WORKSPACE, path), 1)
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
