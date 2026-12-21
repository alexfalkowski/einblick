# frozen_string_literal: true

module Einblick
  module Metrics
    # Exports OTLP metrics and reads the committed points on the local or replacement volume.
    module World
      def prepare_metric_export
        prepare_representative_export('metrics')
      end

      def prepare_metric_fixture(request)
        shift_metric_points(request, Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond))
      end

      def prepare_metric_replay
        prepare_metric_export
        @original_response = export_telemetry('metrics', @payload)
        @original_metric_acknowledged_ns = Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
      end

      def replay_changed_start_and_exemplar
        replay = Google::Protobuf.deep_copy(@request)
        gauge, _, _, histogram = metric_points(replay)
        gauge.start_time_unix_nano += 1
        histogram.exemplars.first.time_unix_nano -= 1
        @response = send_metric_export(replay)
      end

      def replay_changed_points
        replay = Google::Protobuf.deep_copy(@request)
        reorder_metric_attributes(replay)
        change_aggregate_points(replay)
        @response = send_metric_export(replay)
      end

      def export_metrics_without_writable_disk
        with_log_database { |connection| connection.query('CHECKPOINT') }
        with_unwritable_log_directory { @failed_metric_response = export_telemetry('metrics', @payload) }
        with_log_database do |connection|
          @points_after_failure = stored_metric_points(connection)
          @resources_after_failure = metric_header_counts(connection).first
        end
        @response = export_telemetry('metrics', @payload)
        inspect_metric_storage
      end

      def inspect_metric_storage
        @metric_inspected_ns = @original_metric_acknowledged_ns || Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
        with_log_database do |connection|
          @stored_points = stored_metric_points(connection)
          @metric_header_counts = metric_header_counts(connection)
        end
      end

      def reopen_metric_storage
        Nonnative.stop
        Nonnative.start
        inspect_metric_storage
      end

      private

      def shift_metric_points(request, collection_time)
        points = metric_points(request)
        offset = collection_time - points.first.time_unix_nano
        points.each do |point|
          point.time_unix_nano += offset
          point.start_time_unix_nano += offset unless point.start_time_unix_nano.zero?
          point.exemplars.each { |exemplar| exemplar.time_unix_nano += offset }
        end
      end

      def reorder_metric_attributes(request)
        resource = request.resource_metrics.first.resource
        resource.attributes.replace(resource.attributes.to_a.reverse)
        gauge = metric_points(request).first
        gauge.attributes.replace(gauge.attributes.to_a.reverse)
      end

      def change_aggregate_points(request)
        _, sum, _, histogram = metric_points(request)
        sum.as_int += 1
        histogram.bucket_counts[0] += 1
        histogram.bucket_counts[1] -= 1
      end

      def send_metric_export(request)
        export_telemetry('metrics', request.class.encode(request))
      end

      def export_metric_fixture(request, separate_instruments)
        if separate_instruments
          export_metric_instruments(request)
        else
          prepare_export('metrics', request)
          expect(export_telemetry('metrics', @payload).partial_success).to be_nil
        end
      end

      def metric_points(request)
        request.resource_metrics.flat_map do |resource|
          resource.scope_metrics.flat_map do |scope|
            scope.metrics.flat_map { |metric| metric.public_send(metric.data).data_points.to_a }
          end
        end
      end
    end
  end
end
