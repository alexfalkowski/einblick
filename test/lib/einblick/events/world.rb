# frozen_string_literal: true

module Einblick
  module Events
    # Sends the encoded event and its signature through the usual HTTP client.
    class HTTP < Nonnative::HTTPClient
      def deliver(body, headers)
        post('/events', body, headers: headers, read_timeout: 10, open_timeout: 10)
      end
    end

    # Delivers signed CDEvents to the service through the HTTP receiver.
    module World
      SIGNING_SECRET = 'einblick-cucumber-webhook-fixture'

      def configure_event_intake(config)
        config['hooks'] = { 'secrets' => { 'events' => Base64.strict_encode64(SIGNING_SECRET) }, 'key' => 'events' }
      end

      def with_event_intake(retention_hours: nil, &)
        config = YAML.safe_load_file(Startup.config_path)
        config.fetch('queries')['retention'] = "#{retention_hours}h" if retention_hours
        configure_event_intake(config)
        with_config_file(config) { |path| with_server_config(path, &) }
      end

      def deployment_event(action: 'deployed', spec_version: '0.5.1', id: SecureRandom.uuid,
                           source: 'https://infraops.example/events', time: Time.now.utc.iso8601(9))
        type = "dev.cdevents.service.#{action}.0.3.0"
        {
          'specversion' => '1.0', 'id' => id, 'source' => source,
          'subject' => 'checkout', 'datacontenttype' => 'application/json',
          'type' => type, 'time' => time,
          'data' => { 'context' => { 'specversion' => spec_version, 'id' => id, 'source' => source, 'timestamp' => time, 'type' => type },
                      'subject' => deployment_subject }
        }
      end

      def deliver_deployment_event(event, signed: true)
        body = JSON.generate(event)
        headers = { content_type: 'application/cloudevents+json' }
        headers.merge!(event_signature(body)) if signed
        HTTP.new('http://localhost:11000').deliver(body, headers)
      end

      def retain_deployment_deliveries(action)
        @deployment_event = deployment_event(action: action, time: (Time.now - 30).utc.iso8601(9))
        deliveries = deployment_deliveries(action)
        @delivery_started = Time.now
        with_event_intake { @delivery_codes = deliveries.map { |event| deliver_deployment_event(event).code } }
        @delivery_finished = Time.now
        read_deployment_rows
      end

      def reject_deployment_deliveries
        @deployment_event = deployment_event
        rejected = rejected_deployments
        with_event_intake do
          @rejected_codes = rejected.to_h { |reason, event| [reason, deliver_deployment_event(event, signed: reason != :unsigned).code] }
          @valid_delivery_code = deliver_deployment_event(@deployment_event).code
          @conflicting_delivery_code = deliver_deployment_event(conflicting_deployment_event).code
        end
        read_deployment_rows(@deployment_event, *rejected.values)
      end

      def acknowledge_deployment(event)
        expect(deliver_deployment_event(event).code).to be_between(200, 299)
      end

      private

      def deployment_deliveries(action)
        other = deployment_event(action: action, id: @deployment_event.fetch('id'), source: 'https://another.example/events',
                                 time: @deployment_event.fetch('time'))
        retry_data = @deployment_event.fetch('data').to_a.reverse.to_h
        [@deployment_event, @deployment_event.merge('data' => retry_data), other]
      end

      def rejected_deployments
        malformed = deployment_event
        malformed.dig('data', 'subject', 'content')['artifactId'] = 'not-a-package-url'
        newer = deployment_event
        newer['type'] = 'dev.cdevents.service.deployed.0.3.1'
        newer.dig('data', 'context')['type'] = newer.fetch('type')
        {
          unsigned: deployment_event, unsupported: deployment_event(action: 'deleted'),
          newer: newer, older_spec: deployment_event(spec_version: '0.5.0'),
          inconsistent: deployment_event.merge('subject' => 'another-service'), malformed: malformed
        }
      end

      def deployment_subject
        { 'id' => 'checkout', 'content' => { 'artifactId' => 'pkg:oci/checkout@1.2.0',
                                             'environment' => { 'id' => 'production', 'source' => 'https://infraops.example' } } }
      end

      def conflicting_deployment_event
        changed = deployment_event(id: @deployment_event.fetch('id'), time: @deployment_event.fetch('time'))
        changed.fetch('data').fetch('subject').fetch('content')['artifactId'] = 'pkg:oci/checkout@2.0.0'
        changed
      end

      def event_signature(body)
        id = SecureRandom.uuid
        timestamp = Time.now.to_i.to_s
        digest = OpenSSL::HMAC.digest('SHA256', SIGNING_SECRET, [id, timestamp, body].join('.'))
        { webhook_id: id, webhook_timestamp: timestamp, webhook_signature: "v1,#{Base64.strict_encode64(digest)}" }
      end
    end
  end
end
