# frozen_string_literal: true

module Einblick
  module Events
    # Delivers structured events with and without deployment context.
    module World
      def cloud_event
        {
          'specversion' => '1.0', 'id' => SecureRandom.uuid, 'source' => 'https://ci.example/jobs?queue=a+b',
          'type' => 'example.job.completed', 'subject' => "build/#{SecureRandom.hex(6)}", 'region' => 'eu',
          'dataschema' => 'https://ci.example/schema', 'datacontenttype' => 'application/json',
          'data' => { 'sequence' => (2**60) + 1, 'status' => 'success' }
        }
      end

      def build_event(type)
        event = deployment_event
        event['type'] = type
        event.dig('data', 'context')['type'] = type
        event['subject'] = "build-#{SecureRandom.hex(6)}"
        event['data']['subject'] = { 'id' => event.fetch('subject'), 'content' => {} }
        event
      end

      def deliver_cloud_events
        @cloud = cloud_event
        @build = build_event('dev.cdevents.build.started.0.3.0')
        @custom = build_event('dev.cdeventsx.ci-build.queued.0.1.0')
        @empty = cloud_event.except('data', 'subject', 'datacontenttype')
        [@cloud, @build, @custom, @empty].each { |event| acknowledge_event(event) }
        retry_cloud_event
        @cloud_conflicts = delivery_statuses(conflicting_events)
        @invalid_events = delivery_statuses(invalid_events)
        read_cloud_events
      end

      private

      def delivery_statuses(events)
        events.map { |event| deliver_event(event).code }
      end

      def retry_cloud_event
        @first_delivery = Time.now
        acknowledge_event(@cloud.merge('data' => @cloud.fetch('data').to_a.reverse.to_h))
      end

      def conflicting_events
        [@cloud.merge('region' => 'us'), @cloud.merge('subject' => 'other'), @cloud.merge('type' => 'example.other'),
         @cloud.merge('time' => Time.now.utc.iso8601(9)), @cloud.merge('data' => { 'sequence' => 2**60, 'status' => 'success' })]
      end

      def invalid_events
        invalid_custom = build_event(@custom.fetch('type'))
        invalid_custom.dig('data', 'subject')['content'] = 'invalid'
        [@build.except('time'), @build.merge('subject' => 'another'), @cloud.merge('type' => @build.fetch('type')),
         @custom.merge('type' => 'dev.cdeventsx.ci-build.started.0.1.0'), invalid_custom,
         @empty.merge('data_base64' => 'e30='), @cloud.merge('datacontenttype' => 'text/plain', 'data' => 'text')]
      end

      def read_cloud_events
        sql = <<~SQL
          SELECT id, event_type, subject, spec_version, cdevents_version, data_schema, data_content_type, extensions::VARCHAR,
                 uses_received_time, event_timestamp_ns, received_timestamp_ns, service_name, environment_id, artifact_id, content::VARCHAR
          FROM events WHERE id IN (?, ?, ?, ?)
        SQL
        ids = [@cloud, @build, @custom, @empty].map { |event| event.fetch('id') }
        with_stopped_server { log_database { |connection| @cloud_rows = connection.query(sql, *ids).to_a } }
      end
    end
  end
end
