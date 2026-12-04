# frozen_string_literal: true

module MetricsView
  LABELS = {
    'en' => %w[Metrics],
    'de' => %w[Metriken],
    'es' => %w[Métricas]
  }.freeze

  def self.chart(response, protocol, metric)
    Nokogiri::HTML5.fragment(response.body).at_css("[data-protocol='metrics.#{protocol}'] [data-chart='metrics.#{metric}']")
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
    expect(results.at_css('.metrics-runtime > h2').text).to eq('Go runtime')
    expect(results.text).to include('No samples')
    true
  end
end

RSpec::Matchers.define :show_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200), response.body
    %w[http grpc].each do |protocol|
      expect(MetricsView.chart(response, protocol, 'latency')['aria-label']).to eq('Latency (ms)')
      expect(MetricsView.bucket_labels(response, protocol, 'traffic')).to include(a_string_including('4 req/s'))
      expect(MetricsView.bucket_labels(response, protocol, 'latency'))
        .to include(a_string_including('p50 100 ms', 'p95 190 ms', 'p99 198 ms'))
    end
    expect(MetricsView.bucket_labels(response, 'http', 'latency')).to include(a_string_including('Value unavailable'))
    expect(MetricsView.bucket_labels(response, 'grpc', 'spread')).to include(a_string_including('1.98'))
    expect(MetricsView.bucket_labels(response, 'http', 'non_success')).to include(a_string_including('HTTP 4xx 0', 'HTTP 5xx 2'))
    expect(MetricsView.bucket_labels(response, 'grpc', 'non_success')).to include(a_string_including('gRPC non-OK 2'))
    runtime = Nokogiri::HTML5(response.body).at_css('section.metrics-runtime')
    expect(runtime.css('.metrics-instance-label').map { |entry| entry.text.strip }).to eq(%w[worker-a worker-b])
    expect(runtime.css('figure').map { |chart| chart['data-chart'] })
      .to eq(%w[metrics.memory metrics.goroutines metrics.allocations metrics.heap_goal])
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    expect(allocations.css('.metrics-bucket').map { |bucket| bucket['title'] })
      .to include(a_string_including('#1 2 allocations/s', '#2 3 allocations/s'))
    true
  end
end

RSpec::Matchers.define :show_allocation_coverage do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    chart = Nokogiri::HTML5(response.body).at_css("[data-chart='metrics.allocations']")
    readings = chart.css('.metrics-current .metrics-value').to_h do |reading|
      [reading.at_css('.metrics-value-label').text.strip, reading.at_css('strong').text]
    end
    expect(readings).to eq('worker-a' => '8', 'worker-b' => 'No samples')
    bucket = chart.css('.metrics-bucket').find { |link| link['title'].include?('#2 Stale sample') }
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
    charts = panel.css('figure').to_h do |chart|
      values = chart.css('.metrics-current .metrics-value').map { |reading| reading.text.split.join(' ') }
      [chart['aria-label'], values]
    end
    expect(charts).to eq(
      'Latency (ms)' => %w[p50 p95 p99].map { |p| "#{p} #{expected.fetch("#{p} ms")}" },
      'Operations (ops/s)' => ["ops/s #{expected.fetch('ops/s')}"],
      'Errors (ops/s)' => ["ops/s #{expected.fetch('errors/s')}"],
      'Open connections (connections)' => ["connections #{expected.fetch('connections')}"]
    )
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
    expect(chart.css('a.metrics-bucket').map { |bucket| bucket['title'] }).to include(a_string_including('#1 0 count'))
    expect(chart.css('.metrics-bucket').map { |bucket| bucket['data-note'] }).to include('Stale sample')
    expect(chart.at_css('.metrics-current .metrics-coverage').text).to eq('No samples')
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
      expect(document.at_css('nav [aria-current="page"]')['href']).to eq('/metrics')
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
      expect(control['form']).to eq('metrics-bucket-filters')
      expect(control.to_html).not_to include(instance)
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
