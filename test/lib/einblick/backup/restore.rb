# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises startup on a disposable replacement data volume.
    module World
      def prepare_restore_volume
        config = YAML.safe_load_file(BACKUP_CONFIG)
        volume = File.join(BACKUP_WORKSPACE, 'replacement-data')
        FileUtils.rm_rf(volume)
        FileUtils.mkdir_p(volume)
        @restore_path = File.join(volume, 'recent.duckdb')
        config.fetch('duckdb')['path'] = @restore_path
        @restore_config = write_backup_config('restore', config)
      end

      def start_without_previous_backup
        with_floci do
          @initial_backup_keys = @floci.keys
          run_snapshot(@restore_config)
          @restored_rows = restored_rows
        end
      end

      def restore_latest_backup
        with_floci do
          publish_restore_fixture
          add_competing_snapshots
          start_restored_service
          @floci.reject_requests
          with_server_config(@restore_config) { @reopened_response = query_logs }
        end
      end

      def restore_future_backup
        with_floci do
          publish_restore_fixture
          replace_restore_snapshot(@floci.download(@restore_key), Time.now.utc + (2 * 86_400))
          start_restored_service
        end
      end

      def restore_after_interruption
        with_floci do
          publish_restore_fixture
          @floci.hold_download(@restore_key)
          interrupt_restore_download
          @floci.restore
          start_restored_service
        end
      end

      def restore_response_logs(response)
        Einblick::V1::ListLogsResponse.decode_json(response.body).logs.map(&:record)
      end

      private

      def replace_restore_snapshot(bytes, captured_at)
        ["#{@restore_key}.sha256", @restore_key].each { |key| @floci.delete(key) }
        @restore_key = seed_upload(captured_at, bytes)
        @floci.seed_marker(@restore_key, bytes)
      end

      def publish_restore_fixture
        run_snapshot
        @restore_key = @floci.keys.find { |key| key.end_with?('.duckdb') }
        times = log_query_records(@request).map(&:time_unix_nano)
        @query = { 'start_time' => query_time(times.min), 'end_time' => query_time(times.max + 1) }
      end

      def add_competing_snapshots
        bytes = modify_snapshot('DELETE FROM logs')
        @floci.seed_marker(seed_upload(Time.now.utc - 60, bytes), bytes)
        seed_upload(Time.now.utc, bytes)
      end

      def start_restored_service
        @snapshot_size = @floci.download(@restore_key).bytesize
        with_server_config(@restore_config) do |elapsed|
          @restore_elapsed = elapsed
          @restored_response = query_logs
        end
        @restored_rows = restored_rows
        @staged_restore_files = Dir.glob("#{@restore_path}.restore")
      end

      def restored_rows
        DuckDB::Database.open(@restore_path) do |database|
          database.connect { |connection| connection.query(Logs::World::LOGS_SQL, 0).to_a }
        end
      end

      def interrupt_restore_download
        Nonnative.stop
        with_starting_server(@restore_config) do |_output, process|
          wait_for { File.size?("#{@restore_path}.restore").to_i }.to be_positive
          @live_file_during_restore = File.exist?(@restore_path)
          @ready_during_restore = restore_ready?
          Process.kill('KILL', process.pid)
        end
        @interrupted_restore_bytes = File.size("#{@restore_path}.restore")
      ensure
        Nonnative.start
      end

      def restore_ready?
        Nonnative.observability.readiness(open_timeout: 1, read_timeout: 0.25).code == 200
      rescue RestClient::Exceptions::Timeout, Timeout::Error, Errno::ECONNREFUSED
        false
      end

      def modify_snapshot(sql)
        path = File.join(BACKUP_WORKSPACE, 'modified.duckdb')
        File.binwrite(path, @floci.download(@restore_key))
        DuckDB::Database.open(path) do |database|
          database.connect { |connection| connection.query(sql) }
        end
        File.binread(path)
      end
    end
  end
end
