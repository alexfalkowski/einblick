# frozen_string_literal: true

module Einblick
  module Metrics
    # Reconstruct the complete OTLP point independently of the query reader.
    module World
      POINTS_SQL = <<~SQL
        SELECT r.content::VARCHAR, s.content::VARCHAR, d.content::VARCHAR,
               d.metric_kind, m.content, m.attributes::VARCHAR, m.flags, m.int_value, m.double_value,
               m.sample_count, m.distribution::VARCHAR, start_timestamp_ns, event_timestamp_ns, received_timestamp_ns
        FROM metric_points m
        JOIN metric_descriptors d ON d.id = m.descriptor_id
        JOIN metric_scopes s ON s.id = d.scope_id
        JOIN metric_resources r ON r.id = s.resource_id
        WHERE json_contains(r.content, to_json(?::VARCHAR))
        ORDER BY m.id
      SQL

      def export_metric_header_variants
        original = @request.resource_metrics.first
        original.scope_metrics.replace([original.scope_metrics.first])
        later = Google::Protobuf.deep_copy(@request)
        later.resource_metrics.replace(metric_header_variants(original))
        @response = send_metric_export(later)
        @request.resource_metrics.concat(later.resource_metrics.to_a)
      end

      def metric_header_counts(connection)
        connection.query(<<~SQL, @export_marker).to_a.first
          SELECT count(DISTINCT r.id), count(DISTINCT s.id), count(DISTINCT d.id)
          FROM metric_resources r
          LEFT JOIN metric_scopes s ON r.id = s.resource_id
          LEFT JOIN metric_descriptors d ON s.id = d.scope_id
          WHERE json_contains(r.content, to_json(?::VARCHAR))
        SQL
      end

      def stored_metric_points(connection, marker = @export_marker)
        connection.query(POINTS_SQL, marker).to_a.map do |resource, scope, descriptor, kind, *fields|
          point = stored_metric_point(kind, fields)
          [resource, scope, descriptor, point, *fields.last(3)]
        end
      end

      def stored_metric_payloads(connection)
        rows = connection.query(<<~SQL).to_a
          SELECT d.metric_kind, m.content FROM metric_points m
          JOIN metric_descriptors d ON d.id = m.descriptor_id
        SQL
        rows.map do |kind, payload|
          type = kind == 'histogram' ? Opentelemetry::Proto::Metrics::V1::HistogramDataPoint : Opentelemetry::Proto::Metrics::V1::NumberDataPoint
          type.decode(payload)
        end
      end

      private

      def metric_header_variants(original)
        Array.new(5) do |index|
          group = Google::Protobuf.deep_copy(original)
          scope = group.scope_metrics.first
          revise_gauge_reading(scope.metrics.first, index)
          scope.schema_url = 'https://example.org/scope/v2' if index == 3
          group.schema_url = 'https://example.org/resource/v2' if index == 4
          group
        end
      end

      def revise_gauge_reading(metric, index)
        metric.gauge.data_points.first.time_unix_nano += index + 1
        metric.description = 'Updated gauge' if [1, 2].include?(index)
      end

      def stored_metric_point(kind, fields)
        payload, attributes, flags, *values = fields
        start_ns, end_ns = values.last(3)
        point = stored_reading(kind, payload, values)
        point.attributes.replace(Opentelemetry::Proto::Common::V1::KeyValueList.decode_json(attributes).values.to_a)
        point.flags = flags
        point.start_time_unix_nano = start_ns unless kind == 'gauge'
        point.time_unix_nano = end_ns
        point
      end

      def stored_reading(kind, payload, values)
        integer, double, count, distribution = values
        return stored_histogram(payload, count, distribution) if kind == 'histogram'

        stored_number(payload, integer, double)
      end

      def stored_number(payload, integer, double)
        point = Opentelemetry::Proto::Metrics::V1::NumberDataPoint.decode(payload)
        point.as_int = integer unless integer.nil?
        point.as_double = double unless double.nil?
        point
      end

      def stored_histogram(payload, count, distribution)
        point = Opentelemetry::Proto::Metrics::V1::HistogramDataPoint.decode(payload)
        point.count = count
        if distribution
          data = JSON.parse(distribution)
          point.explicit_bounds.replace(data['bounds'] || [])
          point.bucket_counts.replace(data['counts'] || [])
        end
        point
      end
    end
  end
end
