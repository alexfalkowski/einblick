# frozen_string_literal: true

module Einblick
  module Traces
    # Uses the standard trace exporter and inspects the persisted span and context together.
    module World
      SPANS_SQL = <<~SQL
        SELECT resource.content::VARCHAR, scope.content::VARCHAR, span.content::VARCHAR,
               span.start_timestamp_ns, span.end_timestamp_ns, span.received_timestamp_ns
        FROM spans span
        JOIN trace_scopes scope ON scope.id = span.scope_id
        JOIN trace_resources resource ON resource.id = scope.resource_id
        WHERE span.trace_id = from_hex(?)
      SQL

      def acknowledge_roots_with_different_statuses
        @operation = SecureRandom.uuid
        unset = representative_export('traces', marker: @operation)
        trace_spans(unset).first.status = nil
        acknowledge_lookup(unset)

        error = representative_export('traces', marker: @operation)
        publish_query_trace(error)
      end

      def acknowledge_root_in_next_bucket
        request = representative_export('traces', marker: @operation)
        root, child = trace_spans(request)
        shift_span_times(root, child.start_time_unix_nano - root.start_time_unix_nano)
        publish_query_trace(request)
      end

      def prepare_trace_fixture(request)
        trace_id = SecureRandom.random_bytes(16)
        midnight = Time.now.to_i.div(86_400) * 86_400
        shift = (midnight - Time.utc(2026, 11, 20).to_i) * 1_000_000_000
        trace_spans(request).each do |span|
          span.trace_id = trace_id
          shift_span_times(span, shift)
        end
      end

      def prepare_invalid_trace
        request = representative_export('traces')
        parent, child = trace_spans(request)
        parent.end_time_unix_nano = parent.start_time_unix_nano - 1
        child.span_id = ''.b
        prepare_export('traces', request)
      end

      def export_trace_without_writable_disk
        with_log_database { |connection| connection.query('CHECKPOINT') }
        with_unwritable_log_directory { @response = export_telemetry('traces', @payload) }
      end

      def export_repeated_span_names
        export_with_conflicting_names(trace_spans(@request), 'spans', 'operation_name')
      end

      def inspect_trace_storage
        with_log_database { |connection| @stored_spans = stored_spans(connection) }
      end

      def reopen_trace_storage
        Nonnative.stop
        Nonnative.start
        inspect_trace_storage
      end

      def stored_spans(connection, request = @request)
        connection.query(SPANS_SQL, trace_spans(request).first.trace_id.unpack1('H*')).to_a
      end

      private

      def export_trace_resources(*resources)
        batch = @request.class.new(resource_spans: resources)
        export_telemetry('traces', batch.class.encode(batch))
      end

      def shift_span_times(span, shift)
        span.start_time_unix_nano += shift
        span.end_time_unix_nano += shift
        span.events.each { |event| event.time_unix_nano += shift }
      end

      def trace_spans(request)
        request.resource_spans.flat_map { |resource| resource.scope_spans.flat_map { |scope| scope.spans.to_a } }
      end
    end
  end
end
