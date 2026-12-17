# frozen_string_literal: true

module Einblick
  module Backup
    # Delivers events before and during capture and replays a restored event.
    module World
      def prepare_backup_deployment_events
        prepare_expired_backup_logs
        @expired_deployment = deployment_event(time: query_time(@expired_event_time))
        @retained_deployment = deployment_event
        with_event_intake { [@expired_deployment, @retained_deployment].each { |event| acknowledge_deployment(event) } }
        @backup_config_path = event_snapshot_config('event-retention', backup_config_path)
      end

      def verify_backup_with_late_event
        @late_deployment = deployment_event(time: @expired_deployment.fetch('time'))
        with_floci do
          with_interrupted_snapshot_upload { acknowledge_deployment(@late_deployment) }
          @floci.restore
          run_snapshot
          record_event_expiration
        end
      end

      def prepare_deployment_snapshot
        prepare_snapshot
        @deployment_for_restore = deployment_event
        with_event_intake { acknowledge_deployment(@deployment_for_restore) }
        @backup_config_path = event_snapshot_config('event-backup', backup_config_path)
      end

      def restore_deployment_snapshot
        @restore_config = event_snapshot_config('event-restore', @restore_config)
        with_floci do
          run_snapshot
          with_server_config(@restore_config) { @restored_deployment_code = deliver_deployment_event(@deployment_for_restore).code }
        end
        with_log_database { |connection| @source_deployment_rows = backup_deployment_rows(connection) }
        DuckDB::Database.open(@restore_path) do |database|
          database.connect { |connection| @restored_deployment_rows = backup_deployment_rows(connection) }
        end
      end

      private

      def event_snapshot_config(profile, path)
        config = YAML.safe_load_file(path)
        configure_event_intake(config)
        write_backup_config(profile, config)
      end

      def record_event_expiration
        with_log_database do |connection|
          @event_ids_after_first_backup = stored_deployment_ids(connection)
          @logs_after_first_event_backup = connection.query(Logs::World::CLIENT_LOGS_SQL, 0).to_a
        end
        key = @floci.keys.find { |object| object.end_with?('.duckdb.zstd') }
        age_verified_snapshot(key, @floci.download(key))
        run_snapshot
        with_log_database { |connection| @event_ids_after_second_backup = stored_deployment_ids(connection) }
      end

      def stored_deployment_ids(connection)
        connection.query('SELECT id FROM events ORDER BY id').to_a.flatten
      end

      def backup_deployment_rows(connection)
        connection.query(<<~SQL, @deployment_for_restore.fetch('source'), @deployment_for_restore.fetch('id')).to_a
          SELECT event_timestamp_ns, received_timestamp_ns, content::VARCHAR FROM events WHERE source = ? AND id = ?
        SQL
      end
    end
  end
end
