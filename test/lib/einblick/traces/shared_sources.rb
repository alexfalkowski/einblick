# frozen_string_literal: true

module Einblick
  module Traces
    # Exercises trace lookup across separately exported resource and scope headers.
    module World
      def acknowledge_trace_with_shared_sources
        request = representative_export('traces')
        client, peer = request.resource_spans.to_a
        prepare_shared_scopes(client.scope_spans.first, peer.scope_spans.first)
        request.resource_spans.concat(shared_source_exports(client, peer))
        acknowledge_lookup(request)
      end

      private

      def prepare_shared_scopes(client, peer)
        key_value = Opentelemetry::Proto::Common::V1::KeyValue
        attributes = [key_value.new(key: 'test.enabled', value: { bool_value: true }),
                      key_value.new(key: 'test.version', value: { string_value: '1' })]
        client.scope.attributes.replace(attributes)
        peer.scope.attributes.replace(attributes)
        peer.schema_url = 'urn:test:peer-scope'
      end

      def shared_source_exports(client, peer)
        shared = later_export(peer)
        shared.resource = client.resource
        shared.schema_url = client.schema_url
        reordered_resource = later_export(shared)
        reverse_attributes(reordered_resource.resource)
        reordered_scope = later_export(reordered_resource)
        reverse_attributes(reordered_scope.scope_spans.first.scope)
        [shared, reordered_resource, reordered_scope, later_export_with_distinct_scope(reordered_scope)]
      end

      def reverse_attributes(context)
        context.attributes.replace(context.attributes.to_a.reverse)
      end

      def later_export_with_distinct_scope(resource)
        distinct = later_export(resource)
        version = distinct.scope_spans.first.scope.attributes.find { |attribute| attribute.key == 'test.version' }
        version.value.int_value = 1
        distinct
      end

      def later_export(resource)
        later = Google::Protobuf.deep_copy(resource)
        span = later.scope_spans.first.spans.first
        span.span_id = SecureRandom.random_bytes(8)
        shift_span_times(span, 1)
        later
      end
    end
  end
end
