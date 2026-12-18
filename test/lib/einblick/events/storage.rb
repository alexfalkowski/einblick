# frozen_string_literal: true

module Einblick
  module Events
    # Exercises storage failures and retention against the disposable DuckDB file.
    module World
      def deliver_without_event_storage
        @deployment_event = deployment_event
        with_unavailable_event_storage do
          @failed_delivery_code = deliver_deployment_event(@deployment_event).code
        end
        read_deployment_rows
      end

      def with_unavailable_event_storage
        with_stopped_server { log_database { |connection| connection.query('ALTER TABLE events RENAME TO unavailable_events') } }
        begin
          yield
        ensure
          with_stopped_server { log_database { |connection| connection.query('ALTER TABLE unavailable_events RENAME TO events') } }
        end
      end

      def expire_deployments_locally
        older = deployment_event(time: query_time(retention_cutoff - 1))
        @retained_deployment = deployment_event
        # Keep both rows until the restart restores the seven-day retention window.
        offset = with_extended_event_retention do
          acknowledge_deployment(older)
          acknowledge_deployment(@retained_deployment)
          File.size('reports/server.log')
        end
        wait_for_backup_log(offset, 'expired events removed')
        read_deployment_rows(older, @retained_deployment)
      end

      def read_deployment_rows(*events)
        events = [@deployment_event] if events.empty?
        ids = events.map { |event| event.fetch('id') }
        placeholders = (['?'] * ids.size).join(', ')
        sql = <<~SQL
          SELECT source, id, event_type, event_timestamp_ns, received_timestamp_ns,
                 service_name, environment_id, environment_source, artifact_id, content
          FROM events WHERE id IN (#{placeholders}) ORDER BY source
        SQL
        with_stopped_server { log_database { |connection| @deployment_rows = connection.query(sql, *ids).to_a } }
      end

      private

      def with_extended_event_retention(&)
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('queries')['retention'] = '192h'
        with_config_file(config) { |path| with_server_config(path, &) }
      end
    end
  end
end
