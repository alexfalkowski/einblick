# frozen_string_literal: true

module Einblick
  module Traces
    # Reassemble the persisted OTLP span independently of the service reader.
    module World
      SPANS_SQL = <<~SQL
        SELECT resource.content::VARCHAR, scope.content::VARCHAR, span.content,
               span.trace_id, span.span_id, span.parent_span_id, span.operation_name, span.span_kind, span.status_code,
               span.start_timestamp_ns, span.end_timestamp_ns, span.received_timestamp_ns
        FROM spans span
        JOIN trace_scopes scope ON scope.id = span.scope_id
        JOIN trace_resources resource ON resource.id = scope.resource_id
        WHERE span.trace_id = from_hex(?)
      SQL

      def stored_spans(connection, request = @request)
        trace_id = trace_spans(request).first.trace_id.unpack1('H*')
        connection.query(SPANS_SQL, trace_id).to_a.map do |resource, scope, payload, *fields|
          span = Opentelemetry::Proto::Trace::V1::Span.decode(payload)
          restore_span_columns(span, fields)
          [resource, scope, span, fields.last]
        end
      end

      def export_spans_separately
        @request.resource_spans.each do |resource|
          resource.scope_spans.first.spans.each do |span|
            copy = Google::Protobuf.deep_copy(resource)
            copy.scope_spans.first.spans.replace([span])
            expect(export_trace_resources(copy).partial_success).to be_nil
          end
        end
      end

      def stored_trace_header_counts
        with_log_database do |connection|
          connection.query(<<~SQL, trace_spans(@request).first.trace_id.unpack1('H*')).to_a.first
            SELECT count(*), count(DISTINCT s.resource_id), count(DISTINCT s.id)
            FROM spans p JOIN trace_scopes s ON p.scope_id = s.id
            WHERE p.trace_id = from_hex(?)
          SQL
        end
      end

      private

      def stored_span_payloads(connection)
        connection.query('SELECT content FROM spans').to_a.map do |payload,|
          Opentelemetry::Proto::Trace::V1::Span.decode(payload)
        end
      end

      def restore_span_columns(span, fields)
        span.trace_id, span.span_id, parent_id, span.name, span.kind, status = fields
        span.parent_span_id = parent_id if parent_id
        span.status.code = status if span.status
        span.start_time_unix_nano, span.end_time_unix_nano = fields.last(3)
      end
    end
  end
end
