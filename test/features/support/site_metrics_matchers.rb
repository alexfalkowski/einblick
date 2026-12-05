# frozen_string_literal: true

module MetricsView
  LABELS = {
    'en' => %w[Metrics],
    'de' => %w[Metriken],
    'es' => %w[Métricas]
  }.freeze
  TRAFFIC_HINTS = {
    'en' => 'completed requests per second',
    'de' => 'abgeschlossene Anfragen pro Sekunde',
    'es' => 'solicitudes completadas por segundo'
  }.freeze

  def self.chart(response, protocol, metric)
    Nokogiri::HTML5.fragment(response.body).at_css("[data-protocol='#{protocol}'] [data-chart='metrics.#{metric}']")
  end

  def self.bucket_labels(response, protocol, metric)
    chart(response, protocol, metric).css('.metrics-bucket').map { |bucket| bucket['aria-label'] }
  end
end

RSpec::Matchers.define :explain_metrics_charts do
  match(notify_expectation_failures: true) do |charts|
    expect(charts).not_to be_empty
    charts.each do |chart|
      heading = chart.at_css("figcaption h4 .metrics-chart-heading[tabindex='0']")
      hint = heading&.[]('aria-description')
      expect(hint).to match(/\S+\s+\S+/), "Expected guidance for #{chart['aria-label']}"
      expect(hint).not_to eq(heading.text.split.join(' '))
      expect(chart.css('figcaption [title]')).to be_empty
      chart.css('.metrics-bucket').each do |bucket|
        expect(bucket['title']).to eq(bucket['aria-label'])
      end
    end
    true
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
    panels = results.css('[data-protocol]')
    expect(panels.map { |panel| panel.at_css('h3').text }).to eq(protocols)
    panels.each do |panel|
      expect(panel.ancestors('[aria-labelledby="metrics.inbound-heading"]')).not_to be_empty
      labels = panel.css('figure').map { |chart| chart['aria-label'] }
      expect(labels).to eq(['Traffic (req/s)', 'Latency (ms)', 'Non-success requests (req/s)', 'Latency spread (p99/p50)'])
    end
    expect(results.at_css('[aria-labelledby="metrics.system-heading"] > h2').text).to eq('System')
    expect(results.at_css('.metrics-runtime > h3').text).to eq('Go runtime')
    expect(results.at_css('.metrics-filesystem')).to be_nil
    expect(results.css('figcaption .metrics-no-samples:not([hidden])').map(&:text)).to include('No samples')
    expect(results.css('.metrics-unit').map(&:text)).to include('MiB', 'count', 'alloc/s')
    true
  end
end

RSpec::Matchers.define :show_filesystem_metrics do |readings|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    system = Nokogiri::HTML5(response.body).at_css('[aria-labelledby="metrics.system-heading"]')
    expect(system.css('.metrics-panel > h3').map(&:text)).to eq(['Go runtime', 'Filesystem'])
    panel = system.at_css('.metrics-filesystem')
    mounts = panel.css('.metrics-series-label').map { |label| label.text.split(' · ').reverse.join(' ') }
    expect(mounts).to eq(readings.first.keys.drop(1))
    charts = panel.css('figure')
    expect(charts.map { |chart| chart['aria-label'].split(' (').first }).to eq(readings.map { |row| row.fetch('chart') })
    expect(charts).to explain_metrics_charts
    charts.zip(readings).each do |chart, row|
      series = mounts.map { |mount| row.fetch(mount) }
      readings_with_series = series.each_with_index.map { |reading, index| "##{index + 1} #{reading}" }
      expect(chart.css('.metrics-bucket').map { |bucket| bucket['aria-label'] })
        .to include(a_string_including(*readings_with_series)), "Missing the expected bucket in #{row.fetch('chart')}"
    end
    true
  end
end

RSpec::Matchers.define :show_unavailable_filesystem_utilization do
  match(notify_expectation_failures: true) do |response|
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    used = panel.css('[data-chart="metrics.filesystem_used"] .metrics-bucket').find do |bucket|
      bucket['aria-label'].include?('#1 16 GiB')
    end
    expect(used).not_to be_nil, 'Expected the used-space sample without a matching free-space sample'
    utilization = panel.at_css("[data-chart='metrics.filesystem_utilization'] [data-start='#{used['data-start']}']")
    expect(utilization['aria-label']).to include('#1 Value unavailable')
    true
  end
end

RSpec::Matchers.define :show_filesystem_instance do |instance|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    expect(panel.css('.metrics-series-label').map(&:text)).to eq(["/data · #{instance}"])
    expect(panel.css('[data-chart="metrics.filesystem_capacity"] button.metrics-bucket').map { |bucket| bucket['aria-label'] })
      .to include(a_string_including('#1 42 GiB'))
    true
  end
end

RSpec::Matchers.define :show_only_filesystem_mount do |legend, capacity|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    expect(panel).not_to be_nil, 'Expected a Filesystem panel for the retained mount'
    expect(panel.css('.metrics-series-label').map(&:text)).to eq([legend])
    labels = panel.css('[data-chart="metrics.filesystem_capacity"] .metrics-bucket').map { |bucket| bucket['aria-label'] }
    expect(labels).to include(a_string_including("#1 #{capacity}"))
    true
  end
end

RSpec::Matchers.define :report_omitted_filesystem_mounts do
  match(notify_expectation_failures: true) do |response|
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    expect(panel.css('p').map(&:text)).to include('Some mounts are outside the configured result limit.')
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
    expect(runtime.css('.metrics-series-label').map { |entry| entry.text.strip }).to eq(%w[worker-a worker-b])
    expect(runtime.css('.metrics-series-legend [title], .metrics-series-legend [aria-description]')).to be_empty
    expect(runtime.css('figure').to_h { |chart| [chart['data-chart'], chart.at_css('.metrics-unit').text] })
      .to eq('metrics.memory' => 'MiB', 'metrics.goroutines' => 'count', 'metrics.allocations' => 'alloc/s', 'metrics.heap_goal' => 'MiB')
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    expect(allocations.css('.metrics-bucket').map { |bucket| bucket['aria-label'] })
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
    expect(buckets.last['aria-label']).to include('#1 8 alloc/s', '#2 No samples')
    bucket = buckets.find { |link| link['aria-label'].include?('#2 Stale sample') }
    expect(bucket).not_to be_nil
    expect(bucket['aria-label']).to include('#1 Value unavailable')
    expect(bucket['data-note']).to eq('Value unavailable')
    true
  end
end

RSpec::Matchers.define :show_precise_allocation_rates do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    buckets = results.css('[data-chart="metrics.allocations"] .metrics-bucket')
    expect(buckets.css('span[data-value]').map { |reading| reading['data-value'] }.reject(&:empty?)).to eq(%w[0.5 1 0])
    expect(buckets.flat_map { |bucket| bucket['title'].split(' · ') }.grep(%r{ alloc/s\z}))
      .to eq(['#1 0.5 alloc/s', '#1 1 alloc/s', '#1 0 alloc/s'])
    true
  end
end

RSpec::Matchers.define :identify_shortened_metric_instance do |instance|
  match(notify_expectation_failures: true) do |response|
    entry = Nokogiri::HTML5(response.body).at_css('.metrics-series-legend .metrics-series-entry')
    expect(entry.at_css('.metrics-series-label').text).to include('…')
    expect(entry['title']).to eq(instance)
    expect(entry['aria-description']).to eq(instance)
    true
  end
end

RSpec::Matchers.define :identify_metric_instances do |instances|
  match(notify_expectation_failures: true) do |response|
    legend = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem .metrics-series-legend')
    instances.each do |name, id|
      entry = legend.css('li').find { |row| row.at_css('.metrics-series-label').text == "/data · #{name}" }
      expect(entry).not_to be_nil, "Expected a legend entry for #{name}"
      expect(entry.at_css('.metrics-series-entry')['aria-description']).to eq(id)
      expect(entry.at_css('button[data-copy-instance]')['data-copy-instance']).to eq(id)
    end
    true
  end
end

RSpec::Matchers.define :show_metric_instance_selection do |id, previous|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    selected = Nokogiri::HTML5(response.body)
    unfiltered = Nokogiri::HTML5(previous.body)
    expect(selected.at_css('#instance')['value']).to eq(id)
    expect(selected.at_css('#service option[selected]')['value'])
      .to eq(unfiltered.at_css('#service option[selected]')['value'])
    expect(selected.at_css('#protocol option[selected]')['value']).to eq('http')
    expect(selected.at_css('#search-window')['value']).to eq(unfiltered.at_css('#search-window')['value'])
    %w[data-start-time data-end-time].each do |bound|
      expect(selected.at_css('#results')[bound]).to eq(unfiltered.at_css('#results')[bound])
    end
    expect(selected.css('.metrics-filesystem button[data-copy-instance]').map { |button| button['data-copy-instance'] }).to eq([id])
    true
  end
end

RSpec::Matchers.define :show_client_metric_readings do |expected|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results.xpath('./section/h2').map(&:text)).to eq(%w[Inbound Outbound System])
    panels = results.css('[aria-labelledby="metrics.outbound-heading"] .metrics-panel')
    panel = panels.find { |section| section.at_css('h3').text == expected.fetch('client') }
    expect(panel).not_to be_nil
    expect(panel.css('figure')).to explain_metrics_charts
    charts = panel.css('figure').map do |chart|
      expect(chart.css('figcaption .metrics-value')).to be_empty
      values = chart.css('.metrics-bucket').last['aria-label'].split(' · ').drop(1)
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

RSpec::Matchers.define :show_outbound_request_metrics do |readings|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results.at_css('[aria-labelledby="metrics.inbound-heading"]')).to be_nil
    expect(results.css('[data-protocol]')).to be_empty
    outbound = results.at_css('[aria-labelledby="metrics.outbound-heading"]')
    expect(results.xpath('./section/h2').map(&:text)).to eq(%w[Outbound System])
    panels = outbound.css('.metrics-panel')
    expect(panels.map { |panel| panel.at_css('h3').text }).to eq(readings.map { |row| row.fetch('client') })
    panels.zip(readings).each do |panel, row|
      unit = row.fetch('unit')
      charts = panel.css('figure')
      expect(charts.map { |chart| chart['aria-label'] })
        .to eq(["Traffic (#{unit})", 'Latency (ms)', "Errors (#{unit})", 'Latency spread (p99/p50)'])
      expect(charts).to explain_metrics_charts
      charts.zip(%w[traffic latency errors spread]).each do |chart, measure|
        buckets = chart.css('.metrics-bucket').map { |bucket| bucket['aria-label'].split(' · ').drop(1) }
        expect(buckets).to include(a_collection_including(*row.fetch(measure).split(' · ')))
      end
    end
    true
  end
end

RSpec::Matchers.define :show_resource_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(MetricsView.bucket_labels(response, 'http', 'traffic')).to include(a_string_including('2 req/s'))
    expect(MetricsView.bucket_labels(response, 'http', 'non_success')).to include(a_string_including('HTTP 5xx 0'))
    runtime = Nokogiri::HTML5(response.body).at_css('section.metrics-runtime')
    expect(runtime.css('.metrics-series-label').map { |entry| entry.text.strip }).to eq(['worker-a'])
    true
  end
end

RSpec::Matchers.define :show_metrics_goroutine_coverage do
  match(notify_expectation_failures: true) do |response|
    chart = Nokogiri::HTML5(response.body).at_css("[data-chart='metrics.goroutines']")
    expect(chart.css('a.metrics-bucket').map { |bucket| bucket['aria-label'] }).to include(a_string_including('#1 0 goroutines'))
    expect(chart.css('.metrics-bucket').map { |bucket| bucket['data-note'] }).to include('Stale sample')
    expect(chart.at_css('figcaption .metrics-no-samples:not([hidden])').text).to eq('No samples')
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
    results = document.at_css('#results')
    expect(results['lang']).to eq(language)
    expect(results['aria-label']).to eq(MetricsView::LABELS.fetch(language).first)
    expect(results.css('figure')).to explain_metrics_charts
    traffic = results.at_css('[data-chart="metrics.traffic"] .metrics-chart-heading')
    expect(traffic['aria-description']).to include(MetricsView::TRAFFIC_HINTS.fetch(language))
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
    sql = Nokogiri::HTML5(response.body).css('.metrics-panel').find { |panel| panel.at_css('h3').text == 'SQL' }
    buckets = ->(metric) { sql.css("[data-chart='metrics.#{metric}'] .metrics-bucket") }
    errors = buckets.call('operation_errors')
    expect(errors[2]['data-note']).to eq('Value unavailable')
    expect(errors[2].at_css('span')['data-value']).to be_empty
    expect(errors[3]['data-note']).to eq('Partial coverage')
    expect(errors[3].at_css('span')['data-value']).to eq('0')
    expect(buckets.call('operations')[2].at_css('span')['data-value']).to eq('2')
    expect(buckets.call('latency')[2]['aria-label']).to include('p50 7.5 ms')
    true
  end
end

RSpec::Matchers.define :show_selected_metric_bucket do |original|
  match(notify_expectation_failures: true) do |response|
    before = Nokogiri::HTML5(original.body)
    button = before.at_css('.metrics-runtime .metrics-bucket[data-coverage=""]')
    instance = before.at_css('.metrics-series-label').text.strip
    expect(instance).to eq('worker-a')
    before.css('.metrics-bucket').each do |control|
      expect(control.to_html).not_to include(instance)
      form = before.at_css("form##{control['form']}")
      expect(form.at_css('input[name=instance]')['value']).to eq(instance)
      expect(form.at_css('input[name=protocol]')&.[]('value')).to eq(control.ancestors('.metrics-panel').first['data-protocol'])
    end
    expect(button['aria-label']).to include('#1')
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results['data-start-time']).to eq(button['data-start'])
    expect(results['data-end-time']).to eq(button['data-end'])
    expect(results.css('.metrics-series-label').map { |item| item.text.strip }).to eq([instance])
    expect(results.css('.metrics-runtime .metrics-bucket[data-coverage=""]')).not_to be_empty
    true
  end
end
