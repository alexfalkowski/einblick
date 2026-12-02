# frozen_string_literal: true

module Einblick
  module Traces
    EXPORT_OPERATION = Einblick::OTLP::SERVICES.fetch('traces').fetch(:path).delete_prefix('/').freeze

    # Calls the trace RPC methods and follows trace context into a browser request.
    class HTTP < Nonnative::HTTPClient
      def query(method, filters)
        post("einblick.v1.Service/#{method}", JSON.generate(filters),
             headers: { accept: 'application/pbjson', content_type: 'application/pbjson' },
             read_timeout: 10, open_timeout: 10)
      end

      def favicon(traceparent)
        get('/favicon.ico', headers: { traceparent: traceparent }, read_timeout: 5)
      end

      def search(traceparent)
        get('/traces', headers: { traceparent: traceparent }, read_timeout: 5)
      end
    end

    # Exercises trace searches and lookup through the public query transports.
    module World
      def recent_trace_exports
        filters = { 'operation' => EXPORT_OPERATION, 'start_time' => @trace_export_start,
                    'end_time' => Time.now(in: 'UTC').iso8601(9) }
        query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters).traces
      end

      def acknowledge_traces_for_search
        @operation = SecureRandom.uuid
        @search_traces = [:STATUS_CODE_OK, nil].map { |status| publish_search_trace(status) }
        @trace_range = trace_range(@search_traces.first.first, @search_traces.last.last)
      end

      def acknowledge_child_without_root
        request = representative_export('traces')
        child_resource = request.resource_spans.last
        request.resource_spans.replace([child_resource])
        trace_spans(request).first.name = @operation
        publish_query_trace(request)
      end

      def acknowledge_long_span
        request = representative_export('traces')
        parent, child = trace_spans(request)
        @elapsed_ns = (2**63) + 1
        parent.end_time_unix_nano = parent.start_time_unix_nano + @elapsed_ns
        publish_query_trace(request)
        @operation = parent.name
        @trace_range = trace_range(parent, child)
      end

      def find_long_span
        filters = @trace_range.merge('operation' => @operation, 'min_duration' => protobuf_duration(@elapsed_ns))
        @long_span_search = query_trace_http('ListTraces', filters)
      end

      def page_trace_search
        filters = @trace_range.merge('operation' => @operation, 'page_size' => 1)
        first = query_trace_http('ListTraces', filters)
        @search_pages = [
          first,
          query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters.merge('page_token' => first.next_page_token))
        ]
      end

      def find_error_spans
        @error_spans = query_trace_http('ListTraces', @trace_range.merge('operation' => @operation, 'status' => 'STATUS_CODE_ERROR'))
      end

      def select_trace_statuses
        filters = @trace_range.merge('operation' => @operation)
        @status_results = %w[STATUS_CODE_UNSET STATUS_CODE_OK STATUS_CODE_ERROR].to_h do |status|
          page = query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters.merge('status' => status))
          [status, page.traces.to_a]
        end
      end

      def request_invalid_trace_filters
        @invalid_filters = [
          { 'status' => 99 }, { 'min_duration' => '-0.000000001s' }, { 'min_duration' => '18446744073.709551616s' }
        ].map { |filter| trace_http.query('ListTraces', @trace_range.merge(filter)) }
        @max_duration = query_trace_http('ListTraces', @trace_range.merge('min_duration' => '18446744073.709551615s'))
      end

      def find_trace_by_span
        parent = @trace_records.first
        duration = parent.end_time_unix_nano - parent.start_time_unix_nano
        filters = @trace_range.merge(
          'service' => 'e01-client',
          'operation' => parent.name, 'min_duration' => protobuf_duration(duration), 'status' => 'STATUS_CODE_ERROR'
        )
        @trace_matches = query_trace_http('ListTraces', filters)
        @trace_misses = query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters.merge('service' => 'e01-peer'))
        @above_duration = query_trace_http('ListTraces', filters.merge('min_duration' => protobuf_duration(duration + 1)))
      end

      private

      def publish_search_trace(status)
        request = representative_export('traces')
        spans = trace_spans(request)
        spans.each { |span| span.name = @operation }
        spans.last.status = Opentelemetry::Proto::Trace::V1::Status.new(code: status) if status
        publish_query_trace(request)
        spans
      end

      def protobuf_duration(nanoseconds)
        seconds, nanos = nanoseconds.divmod(1_000_000_000)
        format('%<seconds>d.%<nanos>09ds', seconds: seconds, nanos: nanos)
      end

      def trace_range(first, last)
        {
          'start_time' => query_time(first.start_time_unix_nano),
          'end_time' => query_time(last.start_time_unix_nano + 1)
        }
      end

      def publish_query_trace(request)
        prepare_export('traces', request)
        request.resource_spans.reverse_each { |resource| expect(export_trace_resources(resource).partial_success).to be_nil }
      end

      def query_trace_grpc(method, type, filters)
        client = Einblick::V1::Service::Stub.new('localhost:12000', :this_channel_is_insecure, channel_args: Einblick.user_agent)
        client.public_send(method, type.decode_json(JSON.generate(filters)), deadline: Time.now + 3)
      end

      def query_trace_http(method, filters)
        response = trace_http.query(method, filters)
        expect(response.code).to eq(200)
        Einblick::V1.const_get("#{method}Response").decode_json(response.body)
      end

      def trace_http
        @trace_http ||= HTTP.new('http://localhost:11000')
      end
    end
  end
end
