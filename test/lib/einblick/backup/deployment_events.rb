# frozen_string_literal: true

module Einblick
  module Backup
    # Delivers events before and during capture and replays a restored event.
    module World
      def prepare_backup_deployment_events
        prepare_expired_backup_logs
        expired_time = query_time(@expired_event_time)
        @late_deployment = deployment_event(time: expired_time)
        @retained_deployment = deployment_event
        2.times { acknowledge_deployment(deployment_event(time: expired_time)) }
        acknowledge_deployment(@retained_deployment)
      end

      def prepare_deployment_snapshot
        prepare_snapshot
        @deployment_for_restore = deployment_event
        acknowledge_deployment(@deployment_for_restore)
      end

      def restore_deployment_snapshot
        with_floci do
          run_snapshot
          with_server_config(@restore_config) { @restored_deployment_code = deliver_deployment_event(@deployment_for_restore).code }
          with_log_database { |connection| @source_deployment_rows = backup_deployment_rows(connection) }
        end
        DuckDB::Database.open(@restore_path) do |database|
          database.connect { |connection| @restored_deployment_rows = backup_deployment_rows(connection) }
        end
      end

      private

      def stored_deployment_ids
        with_log_database { |connection| connection.query('SELECT id FROM events ORDER BY id').to_a.flatten }
      end

      def backup_deployment_rows(connection)
        connection.query(<<~SQL, @deployment_for_restore.fetch('source'), @deployment_for_restore.fetch('id')).to_a
          SELECT event_timestamp_ns, received_timestamp_ns, content::VARCHAR FROM events WHERE source = ? AND id = ?
        SQL
      end
    end
  end
end
