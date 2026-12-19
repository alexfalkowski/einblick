# frozen_string_literal: true

module Einblick
  module Logs
    # Additional query actions share the established World and process lifecycle.
    module World
      def query_with_expired_budget
        with_server_profile('query_timeout') do
          capture_query_timeout
          query_grpc_logs
        end
        query_logs
      end

      def capture_query_timeout
        started = Process.clock_gettime(Process::CLOCK_MONOTONIC)
        query_logs
        @timeout_response = @response
        @query_elapsed = Process.clock_gettime(Process::CLOCK_MONOTONIC) - started
      end

      def query_with_native_cancellation(setting)
        profile = { 'single-query' => 'query_work', 'two-query' => 'query_work_parallel' }.fetch(setting)
        with_server_profile(profile) do
          capture_concurrent_query_timeouts
          collect_log_pages(@first_log_page)
        end
      end

      def query_unavailable_storage
        with_unavailable_log_storage do
          query_logs
          query_grpc_logs
        end
      end

      def query_with_caller_cancellation
        with_server_profile('query_cancellation') do
          cancel_active_grpc_query
          collect_log_pages(@first_log_page)
        end
      end
    end
  end
end
