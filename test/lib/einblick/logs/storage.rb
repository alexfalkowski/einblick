# frozen_string_literal: true

module Einblick
  module Logs
    # Inspect stored OTLP fields independently of the service's query reader.
    module World
      CLIENT_LOGS_SQL = <<~SQL.freeze
        SELECT r.content::VARCHAR, s.content::VARCHAR, l.content, l.severity_number, l.trace_id, l.span_id, l.message,
               l.timestamp_ns, l.observed_timestamp_ns, l.received_timestamp_ns, l.event_timestamp_ns
        FROM logs l
        JOIN log_scopes s ON s.id = l.scope_id
        JOIN log_resources r ON r.id = s.resource_id
        WHERE l.received_timestamp_ns >= ?
          AND r.id NOT IN (#{EINBLICK_RESOURCE_IDS_SQL})
        ORDER BY l.id
      SQL

      def client_logs(connection, since = 0)
        connection.query(CLIENT_LOGS_SQL, since).to_a.map do |resource, scope, *fields|
          [resource, scope, stored_log_record(fields), *fields.last(4)]
        end
      end

      def stored_log_header_counts
        with_log_database do |connection|
          connection.query(<<~SQL, @query.fetch('service')).to_a.first
            SELECT count(DISTINCT r.id), count(DISTINCT s.id)
            FROM log_resources r JOIN log_scopes s ON s.resource_id = r.id
            WHERE json_contains(r.content, to_json(?::VARCHAR))
          SQL
        end
      end

      private

      def stored_string_log_payloads(connection)
        connection.query('SELECT content FROM logs WHERE message IS NOT NULL').to_a.map do |payload,|
          Opentelemetry::Proto::Logs::V1::LogRecord.decode(payload)
        end
      end

      def stored_log_record(fields)
        payload, severity, trace_id, span_id, message, timestamp, observed = fields
        record = Opentelemetry::Proto::Logs::V1::LogRecord.decode(payload)
        record.time_unix_nano = timestamp
        record.observed_time_unix_nano = observed
        record.severity_number = severity
        record.trace_id = trace_id
        record.span_id = span_id
        record.body = Opentelemetry::Proto::Common::V1::AnyValue.new(string_value: message) unless message.nil?
        record
      end
    end
  end
end
