# frozen_string_literal: true

module Einblick
  module Metrics
    # Publishes filesystem collections at the OTLP request boundaries seen by Metrics.
    module World
      def publish_system_overview
        publish_runtime_overview
        filesystems = metric_query_fixture('metric_filesystems')
        expect(send_metric_export(filesystems).partial_success).to be_nil
      end

      def publish_filesystem_collections(layout)
        publish_metric_query_fixture('metric_space_consumption', separate_instruments: layout == 'separate instruments') do |request|
          export_first_free_point(request) if layout == 'first free point separately'
        end
      end

      def publish_filesystem_with_pending_limit
        publish_metric_query_fixture('metric_live_resize') do |request|
          resource = request.resource_metrics.first
          baseline, usage, limit, recovery = resource.scope_metrics.to_a
          @filesystem_limit = filesystem_request(resource, limit)
          @filesystem_recovery = filesystem_request(resource, recovery)
          expect(send_metric_export(filesystem_request(resource, baseline)).partial_success).to be_nil
          resource.scope_metrics.replace([usage])
        end
      end

      def publish_delayed_filesystem_limit
        expect(send_metric_export(@filesystem_limit).partial_success).to be_nil
      end

      def publish_recovered_filesystem_collection
        expect(send_metric_export(@filesystem_recovery).partial_success).to be_nil
      end

      private

      def export_first_free_point(request)
        resource = request.resource_metrics.first
        prefix = split_first_free_point(resource.scope_metrics.first)
        expect(send_metric_export(filesystem_request(resource, prefix)).partial_success).to be_nil
      end

      def split_first_free_point(scope)
        usage = scope.metrics.find { |metric| metric.name == 'system.filesystem.usage' }
        prefix = Google::Protobuf.deep_copy(usage)
        prefix.sum.data_points.replace([usage.sum.data_points.shift])
        scope.class.new(scope: scope.scope, metrics: [prefix])
      end

      def filesystem_request(resource, scope)
        Einblick::OTLP.request_type('metrics').new(resource_metrics: [{ resource: resource.resource, scope_metrics: [scope] }])
      end
    end
  end
end
