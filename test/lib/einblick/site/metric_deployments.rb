# frozen_string_literal: true

module Einblick
  module Site
    # Sends signed deployments around the selected dashboard range.
    module World
      def publish_metrics_near_retention
        publish_metric_query_fixture(seconds_ago: (7 * 86_400) - 300)
        @metric_range['start_time'] = metric_time(-600)
      end

      def acknowledge_metric_job
        acknowledge_event(cloud_event.merge('subject' => @metric_service, 'time' => metric_time(2)))
      end

      def publish_metric_deployments(deployments)
        timeline = deployments.map do |deployment|
          service = deployment.fetch('service') == 'selected' ? @metric_service : "#{@metric_service}-unrelated"
          deployment.merge('service' => service, 'seconds' => deployment.fetch('offset'),
                           'producer' => 'infraops', 'id' => SecureRandom.uuid)
        end
        acknowledge_deployment_timeline(timeline, anchor: Time.iso8601(@metric_range.fetch('start_time')))
      end

      def open_and_narrow_metric_deployments(instance, limit)
        service = { 'id' => @metric_service, 'transports' => %w[http grpc] }
        with_service_choices([service], max_results: limit) do
          @metric_deployments = open_service_metrics('fixed', filters: { 'instance' => instance })
          # The first bucket spans 100 microseconds, the second one millisecond.
          narrowed = { 'service' => @metric_service, 'instance' => instance,
                       'start_time' => metric_time(Rational('2.9999')), 'end_time' => metric_time(Rational('3.001')) }
          @narrowed_metric_deployments = site_client.submit('/metrics', narrowed, 'en')
          @metric_deployment_bucket = site_client.open_metric_bucket(@metric_deployments, 'en')
        end
      end
    end
  end
end
