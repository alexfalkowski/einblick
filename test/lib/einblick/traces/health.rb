# frozen_string_literal: true

module Einblick
  module Traces
    # Observes scheduled database work through metrics and the trace query API.
    module World
      def observe_duckdb_health_check
        @health_check_window = { 'service' => 'einblick', 'start_time' => Time.now(in: 'UTC').iso8601(9) }
        wait_for_scheduled_database_work
        @health_check_window['end_time'] = Time.now(in: 'UTC').iso8601(9)
        request_traced_search
      end

      def health_check_sql_spans
        %w[sql.conn.query sql.rows].flat_map do |operation|
          filters = @health_check_window.merge('operation' => operation)
          query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters).traces.to_a
        end
      end

      private

      def wait_for_scheduled_database_work
        # Self-export writes also count rows. Allow a full probe interval before waiting for more rows.
        sleep Float(Einblick.config.health.duration.delete_suffix('s'))
        previous = Nonnative.observability.metrics.body
        wait_for { Nonnative.observability.metrics.body }.to have_recorded_duckdb_rows_since(previous)
      end

      # The later search checks that ordinary SQL spans still arrive through the exporter.
      def request_traced_search
        @trace_id = SecureRandom.hex(16)
        trace_http.search("00-#{@trace_id}-#{SecureRandom.hex(8)}-01")
      end
    end
  end
end
