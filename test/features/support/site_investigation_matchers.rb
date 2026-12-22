# frozen_string_literal: true

RSpec::Matchers.define :show_investigation_selection do |selectors|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200), "HTTP #{response.code} for request #{response.headers[:request_id]}"
    document = Nokogiri::HTML5(response.body)
    link = document.at_css('.trace-inspector')&.[]('data-trace-url') || document.at_css('#results')['data-query-url']
    expect(URI.decode_www_form(URI(link).query).to_h).to include(selectors)
  end
end

RSpec::Matchers.define :link_bucket_signals do |selection|
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5(response.body)
    %w[logs traces].each do |view|
      link = document.at_css(".query-navigation a[data-view='#{view}'][href]")
      expect(link).not_to be_nil, "Missing #{view} link on the selected bucket"
      url = URI(link['href'])
      expect(url.path).to eq("/#{view}")
      params = URI.decode_www_form(url.query).to_h
      expect(params).to include(selection)
      expect(params['instance']).to eq(selection['instance'])
    end
    true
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

RSpec::Matchers.define :suggest_instances do |ids|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    links = Nokogiri::HTML5(response.body).css('details[data-instance-options]:not([hidden]) a[href]')
    expect(links.map(&:text)).to match_array(ids)
    true
  end
end

RSpec::Matchers.define :show_exact_search_filters do |filters|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(URI.decode_www_form(URI(results['data-query-url']).query).to_h).to eq(filters)
    true
  end
end
