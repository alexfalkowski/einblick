# frozen_string_literal: true

module Einblick
  module Metrics
    # Exercises discovery and calculations with native metric descriptors.
    module World
      def discover_metrics_by_page
        first = list_metrics('page_size' => 1)
        second = next_metric_page(first, 2)
        @metric_pages = [first, second, next_metric_page(second, 2)]
        @reused_metric_token = metric_http_request('ListMetrics', 'service' => 'other', 'page_token' => first.next_page_token)
        check_damaged_metric_tokens(first.next_page_token)
        @observed_metrics = @metric_pages.flat_map { |page| page.metrics.to_a }
      end

      def query_queue_depth
        instrument = observed_metric('queue.depth')
        first = query_metric(instrument, 'LAST_VALUE', 'page_size' => 1)
        second = query_metric(instrument, 'LAST_VALUE', 'page_size' => 2, 'page_token' => first.next_page_token)
        @queue_pages = [first, second]
        @queue_combined = query_metric(instrument, 'LAST_VALUE', combined)
        @queue_worker = query_metric(instrument, 'LAST_VALUE', 'service_instance_id' => 'worker-a')
      end

      def query_allocations
        metric = 'go.memory.allocations'
        @cumulative_rate = query_metric(observed_metric(metric, :AGGREGATION_TEMPORALITY_CUMULATIVE), 'RATE')
        @delta_rate = query_metric(observed_metric(metric, :AGGREGATION_TEMPORALITY_DELTA), 'RATE')
      end

      def publish_counter_at_retention_cutoff
        @retention_start = Time.now.utc - (7 * 86_400)
        first_sample = ((@retention_start - 30).to_r * 1_000_000_000).to_i
        request = metric_query_fixture('metric_retention', first_sample)
        expect(send_metric_export(request).partial_success).to be_nil
      end

      def query_rates_at_retention_cutoff
        instrument = observed_metric('go.memory.allocations', :AGGREGATION_TEMPORALITY_CUMULATIVE)
        end_time = (@retention_start + 180).iso8601(9)
        @clipped_rate = query_metric(instrument, 'RATE', 'start_time' => (@retention_start - 60).iso8601(9), 'end_time' => end_time)
        @lookback_rate = query_metric(instrument, 'RATE', 'start_time' => (@retention_start + 100).iso8601(9), 'end_time' => end_time)
      end

      def query_request_metrics
        http = observed_metric('http.server.request.duration')
        grpc = observed_metric('rpc.server.call.duration')
        @http_rates = query_metric(http, 'RATE')
        @grpc_rate = query_metric(grpc, 'RATE', combined)
        @http_duration = query_metric(http, 'PERCENTILES', combined)
        @grpc_duration = query_metric(grpc, 'PERCENTILES', combined)
      end

      def request_invalid_and_expired_metric_queries
        instrument = observed_metric('queue.depth')
        @invalid_calc = metric_http_request('QueryMetrics', metric_request(instrument, 'RATE'))
        @unknown_calc = metric_http_request('QueryMetrics', metric_request(instrument, 'UNSPECIFIED'))
        old = Time.now.utc - (8 * 86_400)
        bounds = { 'start_time' => (old - 1).iso8601(9), 'end_time' => old.iso8601(9) }
        @expired_query = metric_http_request('QueryMetrics', metric_request(instrument, 'LAST_VALUE').merge(bounds))
      end

      def read_restored_goroutine_series
        point_time = metric_points(@request).first.time_unix_nano
        @metric_service = 'e01-client'
        @metric_range = { 'start_time' => query_time(point_time), 'end_time' => query_time(point_time + 1) }
        @restored_goroutines = query_metric(observed_metric('go.goroutine.count'), 'LAST_VALUE')
      end

      def collect_einblick_metrics
        @self_metrics_start = Time.now.utc.iso8601(9)
        wait_for { @goroutine_buckets = recent_goroutine_buckets }.to include(have_attributes(coverage: :COVERAGE_OBSERVED))
      end

      def recent_metric_export_trace_ids
        operation = Einblick::OTLP::SERVICES.fetch('metrics').fetch(:path).delete_prefix('/')
        filters = { 'service' => 'einblick', 'operation' => operation, 'start_time' => @self_metrics_start,
                    'end_time' => Time.now.utc.iso8601(9) }
        query_trace_grpc(:list_traces, Einblick::V1::ListTracesRequest, filters).traces.map(&:trace_id)
      end

      private

      def recent_goroutine_buckets
        metrics = list_metrics('service' => 'einblick', 'page_size' => 100).metrics
        instrument = metrics.find { |metric| metric.name == 'go.goroutine.count' }
        return [] unless instrument

        @metric_range = { 'start_time' => @self_metrics_start, 'end_time' => Time.now.utc.iso8601(9) }
        query_metric(instrument, 'LAST_VALUE').time_series.flat_map { |series| series.buckets.to_a }
      end

      def check_damaged_metric_tokens(token)
        bytes = Base64.urlsafe_decode64(token)
        bytes.setbyte(-1, bytes.getbyte(-1) ^ 1)
        damaged = Base64.urlsafe_encode64(bytes, padding: false)
        filters = { 'service' => @metric_service }
        @changed_metric_position = metric_http_request('ListMetrics', filters.merge('page_token' => damaged))
        @damaged_metric_token = metric_http_request('ListMetrics', filters.merge('page_token' => "#{token[0...-2]}\r\n"))
      end

      def queue_buckets(instance)
        series = @queue_pages.flat_map { |page| page.time_series.to_a }.find do |candidate|
          attribute = candidate.resource.resource.attributes.find { |value| value.key == 'service.instance.id' }
          attribute&.value&.string_value == instance
        end
        series.buckets
      end

      def next_metric_page(page, size)
        filters = { 'service' => @metric_service, 'page_size' => size, 'page_token' => page.next_page_token }
        metric_grpc(:list_metrics, Einblick::V1::ListMetricsRequest, filters)
      end

      def combined
        { 'grouping' => 'METRIC_GROUPING_COMBINED' }
      end
    end
  end
end
