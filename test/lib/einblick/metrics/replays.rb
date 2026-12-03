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

      private

      def export_metrics_concurrently(requests)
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
