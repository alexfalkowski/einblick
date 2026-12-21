# frozen_string_literal: true

module Einblick
  module Site
    # Uses exact CloudEvents attributes to distinguish similar job events.
    module World
      def publish_job_events
        @job = cloud_event
        @job_filters = @job.slice('source', 'type', 'subject').merge('page_size' => '1')
        @other_job = @job.merge('id' => SecureRandom.uuid)
        [@job, @other_job, @job.merge('source' => 'https://ci.example/other'),
         @job.merge('id' => SecureRandom.uuid, 'type' => 'example.job.completed.late'),
         @job.merge('id' => SecureRandom.uuid, 'subject' => "#{@job.fetch('subject')}/other")].each do |event|
          acknowledge_event(event)
        end
      end

      def browse_job_events
        page = site_client.open('/events', 'en')
        @job_search = site_client.submit_query_form(page, 'en', submitter: 'Search', layout: 'full', edits: @job_filters)
        @job_page = Nokogiri::HTML5(@job_search.body)
        @job_continuation = site_client.open_next_page(@job_search, 'en')
        change_job_source
        @job_lookup = site_client.submit_query_form(@job_search, 'en', submitter: 'Search', edits: @job.slice('id'))
      end

      private

      def change_job_source
        url = URI(@job_page.at_css('#results a.next[href]')['href'])
        filters = URI.decode_www_form(url.query).to_h.merge('source' => 'https://ci.example/other')
        url.query = URI.encode_www_form(filters)
        @changed_event_page = site_client.open(url.to_s, 'en')
      end
    end
  end
end
