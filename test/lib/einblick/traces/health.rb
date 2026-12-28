# frozen_string_literal: true

module Einblick
  module Traces
    # Observes scheduled database work through metrics and the trace query API.
    module World
      def observe_duckdb_health_check
        @health_check_window = { 'service' => 'einblick', 'start_time' => Time.now(in: 'UTC').iso8601(9) }
        @metrics_before_health_check = duckdb_metrics
        wait_for_scheduled_health_check
        @metrics_after_health_check = duckdb_metrics
        @health_check_window['end_time'] = Time.now(in: 'UTC').iso8601(9)
        request_traced_search
      end

      def duckdb_metrics
        Nonnative.observability.metrics.body
      end

      def health_check_sql_spans
        %w[sql.conn.query sql.rows].flat_map do |operation|
          filters = @health_check_window.merge('operation' => operation)
          query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters).traces.to_a
        end
      end

      private

      def wait_for_scheduled_health_check
        health = Einblick.config.health
        interval = Float(health.duration.delete_suffix('s'))
        timeout = Float(health.timeout.delete_suffix('s'))
        sleep interval + timeout
      end

      # The later search checks that ordinary SQL spans still arrive through the exporter.
      def request_traced_search
        @trace_id = SecureRandom.hex(16)
        traceparent = "00-#{@trace_id}-#{SecureRandom.hex(8)}-01"
        page = site_client.open('/traces', 'en', headers: { traceparent: }, max_redirects: 0)
        expect(page).to show_trace_view('full', 'en', 200)
      end
    end
  end
end
