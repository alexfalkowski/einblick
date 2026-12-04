# frozen_string_literal: true

module MetricsView
  LABELS = {
    'en' => %w[Metrics],
    'de' => %w[Metriken],
    'es' => %w[Métricas]
  }.freeze

  def self.chart(response, protocol, metric)
    Nokogiri::HTML5.fragment(response.body).at_css("[data-protocol='#{protocol}'] [data-chart='metrics.#{metric}']")
  end

  def self.bucket_labels(response, protocol, metric)
    chart(response, protocol, metric).css('.metrics-bucket').map { |bucket| bucket['title'] }
  end
end

RSpec::Matchers.define :offer_metric_services do |services|
  match(notify_expectation_failures: true) do |response|
    select = Nokogiri::HTML5(response.body).at_css('select[name=service]')
    expect(select.css('option').map { |option| option['value'] }).to eq(services)
    expect(select.at_css('option[selected]')['value']).to eq(services.first)
    true
  end
end

RSpec::Matchers.define :show_metrics_protocols do |*protocols|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results.css('[data-protocol] > h2').map(&:text)).to eq(protocols)
    results.css('[data-protocol]').each do |panel|
      labels = panel.css('figure').map { |chart| chart['aria-label'] }
      expect(labels).to eq(['Traffic (req/s)', 'Latency (ms)', 'Non-success requests (req/s)', 'Latency spread (p99/p50)'])
    end
    expect(results.at_css('.metrics-runtime > h2').text).to eq('Go runtime')
    expect(results.text).to include('No samples')
    expect(results.css('.metrics-unit').map(&:text)).to include('MiB', 'count', 'alloc/s')
    true
  end
end

RSpec::Matchers.define :show_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200), response.body
    %w[http grpc].each do |protocol|
      latency = MetricsView.chart(response, protocol, 'latency')
      expect(latency['aria-label']).to eq('Latency (ms)')
      expect(latency.css('figcaption .metrics-value')).to be_empty
      expect(MetricsView.bucket_labels(response, protocol, 'traffic')).to include(a_string_including('4 req/s'))
      expect(MetricsView.bucket_labels(response, protocol, 'latency'))
        .to include(a_string_including('p50 100 ms', 'p95 190 ms', 'p99 198 ms'))
    end
    expect(MetricsView.bucket_labels(response, 'http', 'latency')).to include(a_string_including('Value unavailable'))
    expect(MetricsView.bucket_labels(response, 'grpc', 'spread')).to include(a_string_including('1.98×'))
    expect(MetricsView.bucket_labels(response, 'http', 'non_success')).to include(a_string_including('HTTP 4xx 0', 'HTTP 5xx 2'))
    expect(MetricsView.bucket_labels(response, 'grpc', 'non_success')).to include(a_string_including('gRPC non-OK 2'))
    runtime = Nokogiri::HTML5(response.body).at_css('section.metrics-runtime')
    expect(runtime.css('.metrics-instance-label').map { |entry| entry.text.strip }).to eq(%w[worker-a worker-b])
    expect(runtime.css('figure').to_h { |chart| [chart['data-chart'], chart.at_css('.metrics-unit').text] })
      .to eq('metrics.memory' => 'MiB', 'metrics.goroutines' => 'count', 'metrics.allocations' => 'alloc/s', 'metrics.heap_goal' => 'MiB')
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    expect(allocations.css('.metrics-bucket').map { |bucket| bucket['title'] })
      .to include(a_string_including('#1 2 alloc/s', '#2 3 alloc/s'))
    true
  end
end

RSpec::Matchers.define :show_allocation_coverage do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    runtime = Nokogiri::HTML5(response.body).at_css('.metrics-runtime')
    expect(runtime.css('figcaption .metrics-value')).to be_empty
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    expect(allocations.at_css('figcaption .metrics-partial:not([hidden])').text).to eq('Partial')
    buckets = allocations.css('.metrics-bucket')
    expect(buckets.last['title']).to include('#1 8 alloc/s', '#2 No samples')
    bucket = buckets.find { |link| link['title'].include?('#2 Stale sample') }
    expect(bucket).not_to be_nil
    expect(bucket['title']).to include('#1 Value unavailable')
    expect(bucket['data-note']).to eq('Value unavailable')
    true
  end
end

RSpec::Matchers.define :show_client_metric_readings do |expected|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    panels = Nokogiri::HTML5(response.body).css('.metrics-panel')
    panel = panels.find { |section| section.at_css('h2').text == expected.fetch('client') }
    expect(panel).not_to be_nil
    charts = panel.css('figure').map do |chart|
      expect(chart.css('figcaption .metrics-value')).to be_empty
      values = chart.css('.metrics-bucket').last['title'].split(' · ').drop(1)
      [chart['aria-label'], values]
    end
    expected_charts = [
      ['Operations (ops/s)', ["#{expected.fetch('ops/s')} ops/s"]],
      ['Latency (ms)', %w[p50 p95 p99].map { |p| "#{p} #{expected.fetch("#{p} ms")} ms" }],
      ['Errors (ops/s)', ["#{expected.fetch('errors/s')} ops/s"]],
      ['Open connections (connections)', ["#{expected.fetch('connections')} connections"]]
    ]
    expect(charts).to eq(expected_charts)
    true
  end
end

RSpec::Matchers.define :show_resource_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(MetricsView.bucket_labels(response, 'http', 'traffic')).to include(a_string_including('2 req/s'))
    expect(MetricsView.bucket_labels(response, 'http', 'non_success')).to include(a_string_including('HTTP 5xx 0'))
    runtime = Nokogiri::HTML5(response.body).at_css('section.metrics-runtime')
    expect(runtime.css('.metrics-instance-label').map { |entry| entry.text.strip }).to eq(['worker-a'])
    true
  end
end

RSpec::Matchers.define :show_metrics_goroutine_coverage do
  match(notify_expectation_failures: true) do |response|
    chart = Nokogiri::HTML5(response.body).at_css("[data-chart='metrics.goroutines']")
    expect(chart.css('a.metrics-bucket').map { |bucket| bucket['title'] }).to include(a_string_including('#1 0 goroutines'))
    expect(chart.css('.metrics-bucket').map { |bucket| bucket['data-note'] }).to include('Stale sample')
    expect(chart.at_css('figcaption .metrics-coverage').text).to eq('No samples')
    true
  end
end

RSpec::Matchers.define :show_bounded_metrics_charts do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    plots = document.css('.metrics-plot')
    expect(plots).not_to be_empty
    plots.each { |plot| expect(plot.css('a.metrics-bucket').length).to be_between(1, 60) }
    axes = plots.map { |plot| plot.css('a').map { |link| [link['data-start'], link['data-end']] } }
    expect(axes.uniq.length).to eq(1)
    true
  end
end

RSpec::Matchers.define :show_localized_metrics do |layout, language|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(response.headers[:content_language]).to eq(language)
    expect(response.headers[:vary].downcase).to include('accept-language')
    expect(response.headers[:cache_control]).to eq('no-store')
    if layout == 'full'
      document = Nokogiri::HTML5(response.body)
      expect(document.at_css('html')['lang']).to eq(language)
      expect(document.at_css('h1').text).to eq(MetricsView::LABELS.fetch(language).first)
      current = URI(document.at_css('nav [aria-current="page"]')['href'])
      expect(current.path).to eq('/metrics')
      expect(URI.decode_www_form(current.query).to_h).to include('service' => 'web')
      expect(document.at_css('form select#service option[selected]')['value']).to eq('web')
    else
      document = Nokogiri::HTML5.fragment(response.body)
      expect(response.headers[:einblick_view]).to eq('metrics-results')
    end
    expect(document.at_css('#results')['lang']).to eq(language)
    expect(document.at_css('#results')['aria-label']).to eq(MetricsView::LABELS.fetch(language).first)
    true
  end
end

RSpec::Matchers.define :show_metrics_timeout do
  match do |response|
    response.code == 504 && response.headers[:content_language] == 'es' &&
      response.body.include?('La consulta de métricas agotó el tiempo de espera')
  end
end

RSpec::Matchers.define :show_sql_overflow_coverage do
  match(notify_expectation_failures: true) do |response|
    sql = Nokogiri::HTML5(response.body).css('.metrics-panel').find { |panel| panel.at_css('h2').text == 'SQL' }
    buckets = ->(metric) { sql.css("[data-chart='metrics.#{metric}'] .metrics-bucket") }
    errors = buckets.call('operation_errors')
    expect(errors[2]['data-note']).to eq('Value unavailable')
    expect(errors[2].at_css('span')['data-value']).to be_empty
    expect(errors[3]['data-note']).to eq('Partial coverage')
    expect(errors[3].at_css('span')['data-value']).to eq('0')
    expect(buckets.call('operations')[2].at_css('span')['data-value']).to eq('2')
    expect(buckets.call('latency')[2]['title']).to include('p50 7.5 ms')
    true
  end
end

RSpec::Matchers.define :show_selected_metric_bucket do |original|
  match(notify_expectation_failures: true) do |response|
    before = Nokogiri::HTML5(original.body)
    button = before.at_css('.metrics-runtime .metrics-bucket[data-coverage=""]')
    instance = before.at_css('.metrics-runtime-legend li')['title']
    expect(instance).to eq('worker-a')
    before.css('.metrics-bucket').each do |control|
      expect(control.to_html).not_to include(instance)
      form = before.at_css("form##{control['form']}")
      expect(form.at_css('input[name=instance]')['value']).to eq(instance)
      expect(form.at_css('input[name=protocol]')&.[]('value')).to eq(control.ancestors('.metrics-panel').first['data-protocol'])
    end
    expect(button['title']).to include('#1')
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results['data-start-time']).to eq(button['data-start'])
    expect(results['data-end-time']).to eq(button['data-end'])
    expect(results.css('.metrics-runtime-legend li').map { |item| item['title'] }).to eq([instance])
    expect(results.css('.metrics-runtime .metrics-bucket[data-coverage=""]')).not_to be_empty
    true
  end
end
