# frozen_string_literal: true

module Einblick
  module Site
    # Browses deployment events through the same forms and links as operators.
    module World
      def acknowledge_deployment_timeline(deployments, anchor: deployment_time(Time.now.utc - 120))
        @deployment_anchor = anchor
        @deployment_bounds = deployment_bounds(-60, 10)
        @deployment_suffix = SecureRandom.hex(6)
        @deployment_count = deployments.length
        deployments.each { |deployment| acknowledge_deployment(timeline_deployment(deployment)) }
      end

      def browse_deployment_timeline(service, environment)
        @deployment_service = service
        @deployment_environment = timeline_environment(environment)
        logs = site_client.open("/logs?#{URI.encode_www_form(@deployment_bounds.merge('service' => service))}", 'en')
        @events_from_logs = follow_query_tab(logs, 'events')
        edits = { 'environment' => @deployment_environment, 'page_size' => '1' }
        search = site_client.submit_query_form(@events_from_logs, 'en', submitter: 'Search', layout: 'full', edits: edits)
        @deployment_pages = deployment_pages(search)
      end

      def acknowledge_deployment_near_cutoff
        @deployment_anchor = deployment_time(Time.now.utc - (7 * 86_400))
        @deployment_bounds = deployment_bounds(-300, 600)
        @deployment_suffix = SecureRandom.hex(6)
        @deployment = timeline_deployment('seconds' => '300', 'action' => 'upgraded', 'service' => 'web',
                                          'environment' => 'production', 'version' => '2.0.0',
                                          'producer' => 'primary', 'id' => 'near-cutoff')
        receipt_start = Time.now.utc
        acknowledge_deployment(@deployment)
        @deployment_receipt_range = receipt_start..Time.now.utc
      end

      def investigate_deployment_near_cutoff
        filters = @deployment_bounds.merge('environment' => timeline_environment('production'))
        @deployment_search = site_client.open("/events?#{URI.encode_www_form(filters)}", 'en')
        document = Nokogiri::HTML5(@deployment_search.body)
        disclosure = document.at_css('.event-disclosure summary')
        @deployment_details = document.at_css("##{disclosure['aria-controls']}")
        @deployment_links = follow_deployment_links(@deployment_details)
      end

      def open_expired_deployment_search
        @deployment_anchor = deployment_time(Time.now.utc - (8 * 86_400))
        @deployment_search = site_client.open("/events?#{URI.encode_www_form(deployment_bounds(-300, 300))}", 'en')
      end

      def open_events_in_language(languages)
        @deployment_search = site_client.open('/events', languages)
      end

      def change_environment_in_continuation
        next_page = Nokogiri::HTML5(@deployment_pages.first.body).at_css('#results a.next[href]')
        url = URI(next_page['href'])
        filters = URI.decode_www_form(url.query).to_h.merge('environment' => timeline_environment('production-preview'))
        url.query = URI.encode_www_form(filters)
        @changed_deployment_page = site_client.open(url.to_s, 'en')
      end

      def compare_deployment_search_availability
        page = site_client.open('/events', 'en')
        edits = { 'environment' => "absent-#{SecureRandom.hex(6)}" }
        @empty_deployment_search = site_client.submit_query_form(page, 'en', submitter: 'Search', edits: edits)
        with_unavailable_event_storage do
          @unavailable_deployment_search = site_client.submit_query_form(page, 'en', submitter: 'Search', edits: edits)
        end
      end

      private

      def deployment_pages(first)
        @deployment_count.times.each_with_object([first]) do |_, pages|
          break pages unless Nokogiri::HTML5(pages.last.body).at_css('#results a.next[href]')

          pages << site_client.open_next_page(pages.last, 'en')
        end
      end

      def follow_deployment_links(details)
        %w[Logs Traces].to_h do |view|
          link = details.css('a[href]').find { |action| action.text.strip == "Open #{view}" }
          raise "Missing Open #{view} link in deployment details" unless link

          [view, [link['href'], site_client.open(link['href'], 'en')]]
        end
      end

      def deployment_time(time)
        Time.at(time.to_i, 123_456_789, :nanosecond).utc
      end

      def deployment_bounds(start_seconds, end_seconds)
        { 'start_time' => (@deployment_anchor + start_seconds).iso8601(9), 'end_time' => (@deployment_anchor + end_seconds).iso8601(9) }
      end

      def timeline_environment(environment)
        "#{@deployment_suffix}-#{environment}"
      end

      def timeline_deployment(deployment)
        seconds, action, producer, id = deployment.values_at('seconds', 'action', 'producer', 'id')
        time = (@deployment_anchor + Rational(seconds)).iso8601(9)
        event = deployment_event(action: action, id: "#{@deployment_suffix}-#{id}",
                                 source: "https://#{producer}.example/events", time: time)
        set_deployment_subject(event, deployment)
        event
      end

      def set_deployment_subject(event, deployment)
        service, environment, version = deployment.values_at('service', 'environment', 'version')
        event['subject'] = service
        subject = event.dig('data', 'subject')
        subject['id'] = service
        content = subject.fetch('content')
        content['artifactId'] = "pkg:oci/#{service}@#{version}"
        content.fetch('environment')['id'] = timeline_environment(environment)
      end
    end
  end
end
