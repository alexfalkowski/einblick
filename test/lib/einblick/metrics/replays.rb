# frozen_string_literal: true

module Einblick
  module Metrics
    # Replays metric identities within an export and across concurrent exports.
    module World
      def prepare_acknowledged_gauge
        prepare_metric_export
        seed = Google::Protobuf.deep_copy(@request)
        scopes = seed.resource_metrics.first.scope_metrics
        scopes.replace([scopes.first])
        @original_response = send_metric_export(seed)
      end

      def export_readings_with_gauge_copies
        replay = with_changed_gauge(@request)
        scopes = replay.resource_metrics.first.scope_metrics
        changed = scopes.first
        original = @request.resource_metrics.first.scope_metrics.first
        scopes.replace([*scopes.drop(1), changed, original, changed])
        @response = send_metric_export(replay)
      end

      def prepare_duplicate_metric_groups
        prepare_metric_export
        repeated = Google::Protobuf.deep_copy(@request)
        reorder_metric_attributes(repeated)
        changed = with_changed_gauge(repeated)
        groups = [@request, repeated, changed].map { |request| request.resource_metrics.first }
        repeated.resource_metrics.replace(groups)
        @payload = repeated.class.encode(repeated)
      end

      def prepare_competing_metric_exports
        prepare_metric_export
        @competing_requests = [@request, with_changed_gauge(@request)]
      end

      def export_competing_metrics
        @competing_responses = export_metrics_concurrently(@competing_requests)
        @retried_responses = @competing_requests.map { |request| send_metric_export(request) }
        inspect_metric_storage
      end

      def publish_pool_collections(layout)
        @metric_service = @catalog_service
        @metric_base = (Time.now.to_i.div(60) - 2) * 60 * 1_000_000_000
        request = metric_query_fixture('metric_pool_collections')
        if layout == 'one batch'
          expect(send_metric_export(request).partial_success).to be_nil
        else
          export_pool_collections(request, layout)
        end
        @metric_range = { 'start_time' => metric_time(1), 'end_time' => metric_time(3) }
      end

      def publish_unmatched_pool_waits(count_ms)
        publish_metric_query_fixture('metric_unmatched_pool_waits') do |request|
          scopes = request.resource_metrics.first.scope_metrics
          incomplete = scopes.pop
          expect(send_metric_export(request).partial_success).to be_nil
          scopes.replace([incomplete])
          metric_points(request).first.time_unix_nano = @metric_base + (count_ms * 1_000_000)
        end
      end

      private

      def export_pool_collections(request, layout)
        metric_points(request).map { |point| point.time_unix_nano.div(1_000_000_000) }.uniq.sort.each do |second|
          collection = Google::Protobuf.deep_copy(request)
          keep_pool_collection(collection, second)
          if layout == 'separate instruments'
            export_metric_instruments(collection)
          else
            expect(send_metric_export(collection).partial_success).to be_nil
          end
        end
      end

      def export_metric_instruments(request)
        request.resource_metrics.each do |resource|
          resource.scope_metrics.each do |scope|
            scope.metrics.each do |metric|
              group = { resource: resource.resource, scope_metrics: [{ scope: scope.scope, metrics: [metric] }] }
              expect(send_metric_export(request.class.new(resource_metrics: [group])).partial_success).to be_nil
            end
          end
        end
      end

      def keep_pool_collection(request, second)
        request.resource_metrics.first.scope_metrics.each do |scope|
          scope.metrics.each do |metric|
            points = metric.public_send(metric.data).data_points
            points.replace(points.select { |point| point.time_unix_nano.div(1_000_000_000) == second })
          end
        end
      end

      def export_metrics_concurrently(requests)
        Startup.ensure_running
        start = Queue.new
        clients = requests.map do |request|
          Thread.new do
            start.pop
            send_metric_export(request)
          end
        end
        clients.each { start.push(true) }
        clients.map(&:value)
      end

      def with_changed_gauge(request)
        changed = Google::Protobuf.deep_copy(request)
        metric_points(changed).first.as_int += 1
        changed
      end
    end
  end
end
