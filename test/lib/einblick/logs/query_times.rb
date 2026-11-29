# frozen_string_literal: true

module Einblick
  module Logs
    # Time fixtures retain the same headers and typed records as ordinary queries.
    module World
      def prepare_all_service_query
        request = query_fixture('log_queries')
        start = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        records = log_query_records(request)
        records.each { |record| record.time_unix_nano += start - QUERY_TIME }
        acknowledge_query_export(request)
        @query = { 'start_time' => query_time(start), 'end_time' => query_time(start + 10) }
        @expected_query_records = [5, 9, 8, 4, 7, 3, 2, 1].map { |index| records[index] }
      end

      def query_full_precision_logs
        request = timed_query_export([(2**64) - 1, (2**64) - 2])
        acknowledge_query_export(request)
        @query = { 'start_time' => query_time((2**64) - 2), 'end_time' => query_time(2**64), 'service' => @query_service }
        query_logs('page_size' => 1)
        first_page = Einblick::V1::ListLogsResponse.decode_json(@response.body)
        collect_log_pages(first_page, page_size: 1)
      end

      def query_receipt_time_logs
        request = timed_query_export([0, 0])
        acknowledge_query_export(request)
        @expected_query_records.reverse!
        @query = { 'service' => @query_service, 'start_time' => query_time(@export_started_ns),
                   'end_time' => query_time(Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond) + 1) }
        query_logs
      end

      def query_retention_boundary
        cutoff = retention_cutoff
        prepare_retention_query(cutoff)
        query_logs('page_size' => 1)
        @retained_response = @response
        @cutoff_range = Time.iso8601(query_time(cutoff))..(Time.now.utc - (7 * 86_400))
        query_logs('end_time' => query_time(cutoff))
      end

      def shift_log_fixture_times(request)
        shift = QUERY_SHIFT_SECONDS * 1_000_000_000
        log_query_records(request).each do |record|
          record.time_unix_nano += shift if record.time_unix_nano.positive?
          record.observed_time_unix_nano += shift if record.observed_time_unix_nano.positive?
        end
      end

      def query_fixture_date(value)
        return value unless value.is_a?(String) && value.match?(/\A2026-11-(19|26|27)T/)

        day, clock = value.split('T', 2)
        "#{Date.iso8601(day) + (QUERY_DAY - FIXTURE_DAY)}T#{clock}"
      end

      def retention_cutoff
        Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond) - (7 * 86_400 * 1_000_000_000)
      end

      def prepare_retention_query(cutoff = retention_cutoff)
        expired = cutoff - (60 * 1_000_000_000)
        retained = cutoff + (60 * 1_000_000_000)
        request = timed_query_export([expired, retained])
        acknowledge_query_export(request)
        @retained_record = log_query_records(request).last
        @query.merge!('start_time' => query_time(expired), 'end_time' => query_time(retained + 1))
      end

      def timed_query_export(timestamps)
        request = query_fixture('log_query_times')
        records = request.resource_logs.first.scope_logs.first.log_records
        records.zip(timestamps).each { |record, timestamp| record.time_unix_nano = timestamp }
        @expected_query_records = records.to_a
        request
      end
    end
  end
end
