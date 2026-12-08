# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises daily snapshots with the normal OTLP and object-store boundaries.
    module World
      BACKUP_WORKSPACE = 'reports/backup'
      BACKUP_CONFIG = '.config/backup.yaml'
      RESET_PREFIX = 'snapshots/reset/'

      def prepare_snapshot(event_time: Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond))
        prepare_log_export_on_empty_database(event_time: event_time)
        FileUtils.rm_rf(BACKUP_WORKSPACE)
        FileUtils.mkdir_p(BACKUP_WORKSPACE)
      end

      def publish_and_reopen_snapshot
        with_floci do
          run_snapshot
          @original_snapshot_keys = @floci.keys
          directory = staging_directory
          FileUtils.chmod(0o770, [File.dirname(directory), directory])
          run_snapshot
          inspect_snapshot
        end
      end

      def reconcile_interrupted_snapshot
        with_floci do
          interrupt_snapshot_upload
          @floci.restore
          run_snapshot
          inspect_snapshot
        end
      end

      def reset_after_interrupted_snapshot
        with_floci do
          interrupt_snapshot_upload
          @floci.restore
          run_snapshot(reset_config)
          inspect_snapshot(@floci.keys.select { |key| key.start_with?(RESET_PREFIX) })
        end
      end

      private

      def backup_config_path
        @backup_config_path || BACKUP_CONFIG
      end

      def reset_config
        config = YAML.safe_load_file(BACKUP_CONFIG)
        config.fetch('backup')['prefix'] = RESET_PREFIX
        config.fetch('duckdb')['path'] = File.join(BACKUP_WORKSPACE, 'reset.duckdb')
        write_backup_config('reset', config)
      end

      def write_backup_config(profile, config)
        path = File.join(BACKUP_WORKSPACE, "#{profile}.yaml")
        File.write(path, YAML.dump(config))
        path
      end

      def interrupt_snapshot_upload(event_time: Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond))
        with_interrupted_snapshot_upload { export_logs_after_snapshot(event_time) }
      end

      def with_interrupted_snapshot_upload
        @floci.lose_acknowledgement
        with_server_config(backup_config_path) do
          wait(timeout: 25).for { @floci.acknowledgement_waiting? }.to be(true)
          @snapshot_completion_method = @floci.completion_method
          @interrupted_snapshot_keys = @floci.keys
          yield
          Process.kill('KILL', Nonnative.pool.process_by_name('server').memory.pid)
        end
      end

      def with_floci
        @floci = Floci.new
        @floci.start
        yield
      ensure
        @floci.stop
      end

      def run_snapshot(config = backup_config_path, message: 'DuckDB backup verified', before_start: nil)
        offset = File.size('reports/server.log')
        with_server_config(config, before_start: before_start) do
          wait_for_backup_log(offset, message)
          yield offset if block_given?
        end
      end

      def wait_for_backup_log(offset, message, scheduled_delay: 0, occurrences: 1)
        observation = wait(timeout: scheduled_delay + 25).for { @backup_log = File.read('reports/server.log', nil, offset) }
        observation.to include(message).at_least(occurrences).times
      end

      def inspect_snapshot(keys = @floci.keys)
        @snapshot_keys = keys
        @snapshot_key = @snapshot_keys.find { |key| key.end_with?('.duckdb.zstd') }
        bytes = @floci.download(@snapshot_key)
        @snapshot_marker = @floci.download("#{@snapshot_key}.sha256")
        @expected_snapshot_marker = @floci.marker_for(@snapshot_key, bytes)
        @snapshot_rows = read_snapshot_rows(unpack_snapshot(@snapshot_key, bytes))
        @staged_snapshots = Dir.glob('snapshots/**/{*.duckdb.zstd,.working}', base: BACKUP_WORKSPACE)
      end

      def read_snapshot_rows(bytes)
        path = File.join(BACKUP_WORKSPACE, 'download.duckdb')
        File.binwrite(path, bytes)
        DuckDB::Database.open(path) do |database|
          database.connect { |connection| connection.query(Logs::World::CLIENT_LOGS_SQL, 0).to_a }
        end
      ensure
        FileUtils.rm_f(path)
      end
    end
  end
end
