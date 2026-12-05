# frozen_string_literal: true

RSpec::Matchers.define :show_investigation_selection do |selectors|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    link = document.at_css('.trace-inspector')&.[]('data-trace-url') || document.at_css('#results')['data-query-url']
    expect(URI.decode_www_form(URI(link).query).to_h).to include(selectors)
  end
end

RSpec::Matchers.define :show_investigation_logs do |*messages|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    document.css('.log-row .message').map { |message| message.text.strip }.sort == messages.sort
  end
end

RSpec::Matchers.define :show_investigation_roots do |operation|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    document.css('.trace-row .open-trace').map(&:text) == [operation]
  end
end

RSpec::Matchers.define :show_investigation_metrics do |protocol|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    document.css('.metrics-panel[data-protocol] > h3').map(&:text) == [protocol]
  end
end

RSpec::Matchers.define :show_uncatalogued_service do |service|
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5(response.body)
    expect(response.code).to eq(200)
    expect(document.at_css('#results [role=status]').text).to include('no configured metrics dashboard', service)
    expect(document.css('.metrics-chart')).to be_empty
    true
  end
end
