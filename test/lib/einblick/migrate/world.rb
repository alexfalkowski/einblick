# frozen_string_literal: true

module Einblick
  module Migrate
    # Migration actions use the same service launcher and stopped-file access as
    # log persistence scenarios. SQL fixtures affect only the disposable database.
    module World
      HISTORY_SQL = 'SELECT version FROM goose_db_version ORDER BY id'
      HISTORY_SNAPSHOT_SQL = 'SELECT id, version, applied_at FROM goose_db_version ORDER BY id'

      def migration_snapshot(connection)
        [schema_data(connection), connection.query(HISTORY_SNAPSHOT_SQL).to_a]
      end

      def reopen_current_schema
        with_log_database do |connection|
          @schema_data_before, @migration_history_before = migration_snapshot(connection)
        end
        with_log_database do |connection|
          @schema_data_after, @migration_history_after = migration_snapshot(connection)
        end
      end

      def open_startup_migration_trace
        # Keep the startup spans in the batch until the service can receive its own export.
        batch_timeout = Nonnative.configuration.process_by_name('server').timeout + 1
        start_time = Time.now(in: 'UTC').iso8601(9)
        with_server_config(migration_trace_config(batch_timeout)) do
          link = wait_for_migration_trace(start_time, 2 * batch_timeout)
          @response = site_client.open(link, 'en')
        end
      end

      def attempt_future_migration
        Nonnative.stop
        change_schema_version(2, 3)
        log_database { |connection| @schema_data_before, @migration_history_before = migration_snapshot(connection) }
        attempt_database_start('server.yaml')
      ensure
        log_database { |connection| @schema_data_after, @migration_history_after = migration_snapshot(connection) }
        change_schema_version(3, 2)
        Nonnative.start
      end

      def change_schema_version(from, to)
        log_database { |connection| connection.query('UPDATE goose_db_version SET version = ? WHERE version = ?', to, from) }
      end

      def attempt_conflicting_migration
        Nonnative.stop
        log_database do |connection|
          connection.query(File.read('fixtures/log_schema.sql'))
          connection.query(File.read('fixtures/migration_conflict.sql'))
        end
        attempt_database_start('server.yaml')
        inspect_failed_migration
      ensure
        # Repair only the synthetic conflict and restart through the real
        # application, including when the failed-start attempt raises.
        log_database { |connection| connection.query('DROP TABLE logs') }
        Nonnative.start
      end

      def inspect_failed_migration
        log_database do |connection|
          @failed_schema_tables = connection.query(<<~SQL).to_a
            SELECT table_name FROM information_schema.tables
            WHERE table_schema = current_schema() AND table_name IN ('log_scopes', 'log_resources')
          SQL
          @failed_schema_sequences = connection.query("SELECT sequence_name FROM duckdb_sequences() WHERE sequence_name = 'log_id'").to_a
          @failed_migration_history = connection.query(HISTORY_SQL).to_a
          @failed_schema_conflict = connection.query('SELECT marker FROM logs').to_a
          @migration_probe = connection.query('SELECT marker FROM log_migration_probe').to_a
        end
      end

      def recover_conflicting_migration
        attempt_conflicting_migration
        inspect_migrated_database
        prepare_export('logs', representative_export('logs'))
        @response = export_telemetry('logs', @payload)
        inspect_log_storage
      end

      def inspect_migrated_database
        with_log_database do |connection|
          @schema_data_after = schema_data(connection)
          @migration_history = connection.query(HISTORY_SQL).to_a
          @migration_probe = connection.query('SELECT marker FROM log_migration_probe').to_a
          connection.query('DROP TABLE log_migration_probe')
        end
      end

      private

      def migration_trace_config(timeout)
        config = YAML.safe_load_file('.config/server.yaml')
        tracer = config.fetch('telemetry').fetch('tracer')
        tracer['batch_timeout'] = "#{timeout}s"
        tracer['export_timeout'] = "#{timeout}s"
        path = 'reports/migration_trace.yaml'
        File.write(path, YAML.dump(config))
        path
      end

      def wait_for_migration_trace(start_time, timeout)
        filters = { 'custom' => '1', 'operation' => 'sql.duckdb.migrate', 'start_time' => start_time,
                    'end_time' => Time.now(in: 'UTC').iso8601(9) }
        path = "/traces?#{URI.encode_www_form(filters)}"
        link = nil
        # Each search adds spans to the export the scenario is waiting for.
        wait(timeout: timeout, delay: 1).for do
          page = site_client.open(path, 'en')
          link = Nokogiri::HTML5(page.body).at_css('.trace-row a.open-trace')&.[]('href')
        end.to be_a(String)
        link
      end
    end
  end
end
