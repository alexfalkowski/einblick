# frozen_string_literal: true

module Einblick
  module Traces
    # Exercises replay and conflict handling within and across trace exports.
    module World
      def export_trace_replays
        parent, child = @request.resource_spans.to_a
        @trace_replays = Array.new(2) { export_trace_resources(child) }
        changed = trace_copy_with_end(child) { |span| span.end_time_unix_nano + 1 }
        @response = export_trace_resources(changed, parent)
      end

      def prepare_trace_statuses
        request = representative_export('traces')
        parent, child = trace_spans(request)
        parent.status = Opentelemetry::Proto::Trace::V1::Status.new
        child.status = nil
        prepare_export('traces', request)
      end

      def replay_unchanged_trace
        @trace_acknowledged_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        @response = export_trace_resources(*@request.resource_spans)
      end

      def replay_trace_statuses
        changed = Google::Protobuf.deep_copy(@request)
        parent, child = trace_spans(changed)
        parent.status, child.status = child.status, parent.status
        @changed_status_response = export_trace_resources(*changed.resource_spans)
        @response = export_trace_resources(*@request.resource_spans, *changed.resource_spans)
      end

      def export_trace_with_malformed_parent_id(length)
        parent, child = @request.resource_spans.to_a
        malformed = Google::Protobuf.deep_copy(parent)
        malformed.scope_spans.first.spans.first.parent_span_id = "\x01".b * length

        @malformed_parent_response = export_trace_resources(malformed)
        @mixed_parent_response = export_trace_resources(malformed, child)
      end

      def retry_trace_with_corrected_parent_id
        @response = export_trace_resources(@request.resource_spans.first)
      end

      def prepare_shared_trace_headers
        request = representative_export('traces')
        request.resource_spans.each do |resource|
          spans = resource.scope_spans.first.spans
          other = Google::Protobuf.deep_copy(spans.first)
          other.span_id = SecureRandom.random_bytes(8)
          spans << other
        end
        prepare_export('traces', request)
      end

      def acknowledge_shared_trace_headers
        prepare_shared_trace_headers
        @response = export_telemetry('traces', @payload)
        @trace_acknowledged_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
      end

      def replay_mixed_trace_headers
        @response = export_trace_resources(*mixed_trace_headers)
      end

      def export_mixed_trace_headers
        @response = export_trace_resources(*@request.resource_spans, *mixed_trace_headers)
      end

      def export_new_span_copies
        original = @request.resource_spans.first
        invalid = trace_copy_with_end(original) { |span| span.start_time_unix_nano - 1 }
        changed = trace_copy_with_end(original) { |span| span.end_time_unix_nano + 1 }
        @response = export_trace_resources(invalid, *@request.resource_spans, original, changed, *trace_conflicts(original))
      end

      private

      def mixed_trace_headers
        mixed, changed_scope = Google::Protobuf.deep_copy(@request).resource_spans.to_a
        scope = changed_scope.scope_spans.first
        mixed.scope_spans.first.spans.concat(scope.spans.to_a)
        scope.schema_url = 'urn:test:changed-scope'
        [mixed, changed_scope, matching_child_replays]
      end

      # Replay one child twice with matching headers. The other child has only conflicts.
      def matching_child_replays
        matching = Google::Protobuf.deep_copy(@request.resource_spans.last)
        spans = matching.scope_spans.first.spans
        spans[1] = spans.first
        matching
      end

      def trace_conflicts(original)
        changed_event = Google::Protobuf.deep_copy(original)
        changed_event.scope_spans.first.spans.first.events.first.name = 'changed event'
        changed_resource = Google::Protobuf.deep_copy(original)
        changed_resource.schema_url = 'urn:test:changed-resource'
        changed_scope = Google::Protobuf.deep_copy(original)
        changed_scope.scope_spans.first.schema_url = 'urn:test:changed-scope'
        [changed_event, changed_resource, changed_scope]
      end

      def trace_copy_with_end(resource)
        copy = Google::Protobuf.deep_copy(resource)
        span = copy.scope_spans.first.spans.first
        span.end_time_unix_nano = yield span
        copy
      end
    end
  end
end
