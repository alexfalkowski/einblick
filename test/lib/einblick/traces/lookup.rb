# frozen_string_literal: true

module Einblick
  module Traces
    # Looks up retained spans by trace ID.
    module World
      def acknowledge_query_trace(large: false)
        request = representative_export('traces', marker: "<script>trace operation</script> #{SecureRandom.uuid}")
        expand_trace(request.resource_spans.last) if large
        acknowledge_lookup(request)
      end

      def acknowledge_trace_with_shared_sources
        request = representative_export('traces')
        client, peer = request.resource_spans.to_a
        peer.scope_spans.first.schema_url = 'urn:test:peer-scope'
        later = later_export(peer)
        later.resource = client.resource
        later.schema_url = client.schema_url
        request.resource_spans.push(later, later_export(later))
        acknowledge_lookup(request)
      end

      def acknowledge_trace_ancestry(relationships)
        request = representative_export('traces')
        request.resource_spans.pop
        spans = request.resource_spans.first.scope_spans.first.spans
        original = spans.first
        spans.replace(relationships.map.with_index { |row, i| span_with_parent(original, row, i) })
        acknowledge_lookup(request)
      end

      def queried_spans
        @trace_lookup.resources.flat_map { |resource| resource.scopes.flat_map { |scope| scope.spans.to_a } }
      end

      def export_with_trace_context
        request = representative_export('traces')
        @trace_records = trace_spans(request)
        parent = @trace_records.first
        @trace_id = parent.trace_id.unpack1('H*')
        @traceparent = "00-#{@trace_id}-#{parent.span_id.unpack1('H*')}-01"
        @trace_export_start = Time.now(in: 'UTC').iso8601(9)
        response = export_telemetry('traces', request.class.encode(request), metadata: { 'traceparent' => @traceparent })
        expect(response).to have_attributes(partial_success: nil)
      end

      def request_favicon_with_trace_context
        # The browser span travels in a later batch, giving any recursive export span time to arrive.
        wait_for { retained_span_names }.to include(EXPORT_OPERATION)
        trace_http.favicon(@traceparent)
      end

      def retained_span_names
        lookup_retained_trace
        queried_spans.map { |span| span.record.name }
      end

      def query_trace_with_expired_budget
        with_server_profile('query_timeout') do
          offset = File.size('reports/server.log')
          @trace_timeout = trace_http.query('GetTrace', { 'trace_id' => @trace_id })
          @query_diagnostics = local_diagnostics(offset)
        end
      end

      def lookup_unknown_trace
        @trace_lookup = query_trace_http('GetTrace', { 'trace_id' => SecureRandom.hex(16) })
      end

      def acknowledge_trace_across_retention
        request = representative_export('traces')
        parent, child = trace_spans(request)
        shift_span_times(parent, -8 * 86_400 * 1_000_000_000)
        shift_span_times(child, 8 * 86_400 * 1_000_000_000)
        publish_query_trace(request)
        @trace_records = [parent, child]
        @trace_id = child.trace_id.unpack1('H*')
      end

      def lookup_retained_trace
        @trace_lookup = query_trace_grpc(:get_trace, Einblick::V1::GetTraceRequest, { 'trace_id' => @trace_id })
      end

      private

      def acknowledge_lookup(request)
        publish_query_trace(request)
        @trace_request = request
        @trace_records = trace_spans(request)
        @trace_id = @trace_records.first.trace_id.unpack1('H*')
        @trace_range = trace_range(@trace_records.first, @trace_records.last)
      end

      def later_export(resource)
        later = Google::Protobuf.deep_copy(resource)
        span = later.scope_spans.first.spans.first
        span.span_id = SecureRandom.random_bytes(8)
        shift_span_times(span, 1)
        later
      end

      def span_with_parent(original, row, offset)
        span = Google::Protobuf.deep_copy(original)
        span.span_id = [Integer(row.fetch('span'))].pack('Q>')
        parent = row.fetch('parent')
        span.parent_span_id = [Integer(parent)].pack('Q>') unless parent == 'root'
        shift_span_times(span, offset)
        span
      end

      def expand_trace(resource)
        spans = resource.scope_spans.first.spans
        child = spans.first
        100.times do |index|
          copy = Google::Protobuf.deep_copy(child)
          copy.span_id = [index + 1].pack('Q>')
          copy.start_time_unix_nano += index + 1
          spans << copy
        end
      end
    end
  end
end
