# frozen_string_literal: true

module Einblick
  module Metrics
    # Publishes pool collections with selected wait instruments omitted.
    module World
      def publish_pool_collections_with_missing_waits(pool, readings)
        names = {
          'count' => %w[db.sql.connection.wait],
          'duration' => %w[db.sql.connection.wait_duration],
          'count and duration' => %w[db.sql.connection.wait db.sql.connection.wait_duration]
        }.fetch(readings)

        publish_metric_query_fixture('metric_pool_collections') do |request|
          omit_pool_wait_readings(request, pool, names)
        end
      end

      private

      def omit_pool_wait_readings(request, pool, names)
        request.resource_metrics.first.scope_metrics.first.metrics.each do |metric|
          next unless names.include?(metric.name)

          points = metric.sum.data_points
          points.replace(points.reject { |point| pool_reading?(point, pool) })
        end
      end

      def pool_reading?(point, pool)
        point.attributes.any? { |attribute| attribute.key == 'pool.name' && attribute.value.string_value == pool }
      end
    end
  end
end
