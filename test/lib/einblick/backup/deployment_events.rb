# frozen_string_literal: true

module Einblick
  module Backup
    # Delivers events before and during capture and replays a restored event.
    module World
      def prepare_backup_deployment_events
        prepare_expired_backup_logs
        @expired_deployment = deployment_event(time: query_time(@expired_event_time))
        acknowledge_event(cloud_event.except('data', 'subject').merge('time' => query_time(@expired_event_time)))
        @retained_deployment = deployment_event
        [@expired_deployment, @retained_deployment].each { |event| acknowledge_event(event) }
      end

      def verify_backup_with_late_event
        @late_deployment = deployment_event(time: @expired_deployment.fetch('time'))
        with_floci do
          with_interrupted_snapshot_upload { acknowledge_event(@late_deployment) }
          @floci.restore
          run_snapshot
          record_event_expiration
        end
      end

      def prepare_event_snapshot
        prepare_snapshot
        @events_for_restore = [deployment_event, cloud_event]
        @events_for_restore.each { |event| acknowledge_event(event) }
      end

      def restore_event_snapshot
        with_floci do
          run_snapshot
          with_server_config(@restore_config) { @events_for_restore.each { |event| acknowledge_event(event) } }
        end
        with_log_database { |connection| @source_event_rows = backup_event_rows(connection) }
        DuckDB::Database.open(@restore_path) do |database|
          database.connect { |connection| @restored_event_rows = backup_event_rows(connection) }
        end
      end

      private

      def record_event_expiration
        with_log_database do |connection|
          @event_ids_after_first_backup = stored_deployment_ids(connection)
          @logs_after_first_event_backup = client_logs(connection)
        end
        key = @floci.keys.find { |object| object.end_with?('.duckdb.zstd') }
        age_verified_snapshot(key, @floci.download(key))
        run_snapshot
        with_log_database { |connection| @event_ids_after_second_backup = stored_deployment_ids(connection) }
      end

      def stored_deployment_ids(connection)
        connection.query('SELECT id FROM events ORDER BY id').to_a.flatten
      end

      def backup_event_rows(connection)
        ids = @events_for_restore.map { |event| event.fetch('id') }
        connection.query(<<~SQL, *ids).to_a
          SELECT source, id, subject, event_timestamp_ns, received_timestamp_ns, uses_received_time, extensions::VARCHAR, content::VARCHAR
          FROM events WHERE id IN (?, ?) ORDER BY id
        SQL
      end
    end
  end
end
