# frozen_string_literal: true

RSpec::Matchers.define :show_events_for_selection do |service, bounds|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200), "HTTP #{response.code} opening Events from Logs (request #{response.headers[:request_id]})"
    document = Nokogiri::HTML5(response.body)
    expect(document.at_css('.query-navigation [aria-current=page]')['data-view']).to eq('events')
    expect(document.at_css('#event-filters select[name=service] option[selected]')['value']).to eq(service)
    expect(document.css('#event-filters input[name=start_time], #event-filters input[name=end_time]').to_h do |input|
      [input['name'], input['value']]
    end).to eq(bounds)
  end
end

RSpec::Matchers.define :show_deployment_timeline do |deployments, anchor, service, environment|
  match(notify_expectation_failures: true) do |responses|
    expect(responses).to all(have_attributes(code: 200))
    pages = responses.map { |response| Nokogiri::HTML5(response.body) }
    expect(pages.first.css('#results thead th').take(5).map { |heading| heading.text.strip }).to eq(
      %w[Occurred Action Service Environment Artifact]
    )
    expect(pages.last.at_css('#results a.next[href]')).to be_nil, 'The last matching deployment should exhaust the search'
    expect(pages.map { |page| page.css('#results .event-row').length }).to eq(Array.new(deployments.length, 1))

    rows = pages.flat_map { |page| page.css('#results .event-row').map { |row| deployment_cells(row) } }
    expected = deployments.map do |deployment|
      time = (anchor + Integer(deployment.fetch('seconds'))).iso8601(9)
      [time, deployment.fetch('action'), service, environment, "pkg:oci/#{service}@#{deployment.fetch('version')}"]
    end
    expect(rows).to eq(expected)
  end

  def deployment_cells(row)
    fields = row.css('th,td').drop(1).take(4).map { |field| field.text.strip }
    [row.at_css('time')['datetime'], *fields]
  end
end

RSpec::Matchers.define :show_rejected_deployment_continuation do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(400), 'Changing environments requires starting a new search'
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results.at_css('[role=alert]')).not_to be_nil
    expect(results.css('.event-row')).to be_empty
  end
end

RSpec::Matchers.define :show_deployment_activity do |total|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    chart = document.at_css('.activity-summary')
    expect(chart['data-total-label']).to eq(total == 1 ? '1 match' : "#{total} matches")
    expect(chart.css('.activity-bar').sum { |bar| bar['data-count'].to_i }).to eq(total)
    expect(document.css('#results .event-row').length).to eq(1)
  end
end

RSpec::Matchers.define :show_deployment_continuation do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    expect(results.css('.event-row').length).to eq(1)
    expect(results.at_css('template[data-event-activity]')).to be_nil
  end
end

RSpec::Matchers.define :show_selected_deployment_activity do |bucket, filters|
  match(notify_expectation_failures: true) do |response|
    url = URI(bucket['href'])
    expect(url.path).to eq('/events')
    bounds = { 'start_time' => bucket['data-start'], 'end_time' => bucket['data-end'] }
    expect(URI.decode_www_form(url.query).to_h).to eq(filters.merge(bounds))
    expect(response).to show_deployment_activity(bucket['data-count'].to_i)
  end
end

RSpec::Matchers.define :show_localized_events do |heading, activity, environment, language|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(response.headers[:content_language]).to eq(language)
    expect(response.headers[:vary].downcase).to include('accept-language')
    expect(response.headers[:cache_control]).to eq('no-store')
    document = Nokogiri::HTML5(response.body)
    expect(document.at_css('main h1').text.strip).to eq(heading)
    activity_heading = document.at_css('#activity-heading')
    expect(activity_heading.text.strip).to eq(activity)
    expect(activity_heading['aria-description']).not_to be_empty
    expect(document.at_css('.query-navigation a[data-view=events]').text.strip).to eq(heading)
    input = document.at_css('#event-filters input[name=environment]')
    expect(document.at_css("#event-filters label[for=#{input['id']}]").text.strip).to eq(environment)
  end
end

RSpec::Matchers.define :show_deployment_details do |deployment, receipt_range|
  match(notify_expectation_failures: true) do |details|
    content = deployment.dig('data', 'subject', 'content')
    summary = details.at_css('.detail-summary')
    expect(summary.text).to include(content.fetch('artifactId'), content.dig('environment', 'id'))
    expect(summary.css('dt').map(&:text)).to eq(%w[Occurred Received])

    sections = details.css('.detail-sections > details')
    expect(sections.map { |section| section.at_css('summary').text }).to eq(['Source', 'Timing and IDs'])
    expect(sections).to all(satisfy('start collapsed') { |section| section['open'].nil? })
    source, timing = sections
    expect(source.text).to include(deployment.fetch('source'), content.dig('environment', 'source'))
    expect(timing.text).to include(deployment.fetch('id'))

    exact_times = timing.css('time[datetime]').map { |time| time['datetime'] }
    expect(summary.css('time[datetime]').map { |time| time['datetime'] }).to eq(exact_times)
    occurred, received = exact_times.map { |time| Time.iso8601(time) }
    expect(occurred).to eq(Time.iso8601(deployment.fetch('time'))), 'Occurrence time should retain all fractional seconds'
    expect(receipt_range).to cover(received), 'Receipt time should fall within the acknowledged HTTP delivery'

    actions = timing.at_css('dl + .detail-actions')
    expect(actions.css('a[href]').map(&:text)).to all(start_with('Open '))
    expect(actions.text).to include('These links keep the service and time range but omit the environment filter.',
                                    'Dashboard resource filters still apply.')
  end
end

RSpec::Matchers.define :show_deployment_search_outcome do |status, message|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(status), "HTTP #{response.code} for Events search (request #{response.headers[:request_id]})"
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    expect(results.css('.event-row')).to be_empty
    if status == 200
      expect(results.at_css('.empty-state').text).to include(message)
      expect(results.at_css('[role=alert]')).to be_nil
    else
      expect(results.at_css('[role=alert]').text).to include(message)
      expect(results.at_css('.empty-state')).to be_nil
    end
  end
end
