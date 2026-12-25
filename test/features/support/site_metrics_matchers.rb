# frozen_string_literal: true

module MetricsView
  LABELS = {
    'en' => %w[Metrics],
    'de' => %w[Metriken],
    'es' => %w[Métricas]
  }.freeze
  REQUEST_CHARTS = {
    'req/min' => ['Request rate (req/min)', 'Error share (%)', 'Duration (ms)', 'Failed requests (req/min)'],
    'calls/min' => ['Call rate (calls/min)', 'Error share (%)', 'Duration (ms)', 'Failed calls (calls/min)'],
    'ops/min' => ['Operation rate (ops/min)', 'Error share (%)', 'Duration (ms)', 'Failed operations (ops/min)']
  }.freeze
  REQUEST_RATES = { 'en' => 'Request rate', 'de' => 'Anfragerate', 'es' => 'Tasa de solicitudes' }.freeze
  TRAFFIC_HINTS = {
    'en' => 'completed requests per minute',
    'de' => 'abgeschlossene Anfragen pro Minute',
    'es' => 'solicitudes completadas por minuto'
  }.freeze

  def self.chart(response, protocol, metric)
    Nokogiri::HTML5.fragment(response.body).at_css("[data-protocol='#{protocol}'] [data-chart='metrics.#{metric}']")
  end

  def self.bucket_labels(response, protocol, metric)
    chart(response, protocol, metric).css('.metrics-bucket').map { |bucket| bucket['aria-label'] }
  end

  def self.instance_ids(page)
    page.css('details[data-instance-options] a[href]').map(&:text)
  end

  def self.bucket_at(panel, chart, start)
    panel.at_css("[data-chart='metrics.#{chart}'] [data-start='#{Time.iso8601(start).utc.iso8601}']")
  end
end

RSpec::Matchers.define :show_metric_deployments do |service, expected_deployments|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    charts = document.css('.metrics-chart')
    expect(charts).not_to be_empty
    expected = expected_deployments.map do |action, time, environment, version|
      [action, time, "Environment #{environment}", "Artifact pkg:oci/#{service}@#{version}"]
    end
    expect(document.at_css('.metrics-deployment-list[popover]')['aria-label']).to eq('Deployment details')
    expect(document.at_css('.metrics-deployment-details:not([hidden]) summary').text).to eq('Deployment details')
    details = document.css('.metrics-deployment-details li')
    expect(details.size).to eq(expected.size)
    descriptions = details.to_h do |detail|
      time = detail.at_css('time')
      clock = time['datetime'].split('T').last.delete_suffix('Z')
      expect(time.text).to end_with("#{clock} UTC")
      [detail['id'], [detail.at_css('strong').text, time['datetime'], *detail.css('span.tooltip-row').map(&:text)]]
    end
    expect(descriptions.values).to match_array(expected)
    expect(charts).to all(position_metric_deployments(descriptions))
    true
  end
end

RSpec::Matchers.define :position_metric_deployments do |descriptions|
  match(notify_expectation_failures: true) do |chart|
    deployments = chart.css('.metrics-deployment[role="img"][tabindex="0"][aria-label="Deployment"]')
    expect(deployments.map { |deployment| deployment['aria-describedby'] }).to match_array(descriptions.keys)
    expect(chart.css('.metrics-deployment:not([hidden])')).to be_empty

    buckets = chart.css('.metrics-bucket')
    start = Time.iso8601(buckets.first['data-start'])
    finish = Time.iso8601(buckets.last['data-end'])
    icons = { 'Deployed' => 'rocket', 'Upgraded' => 'arrow-up', 'Rolled back' => 'undo-2' }
    occurrences = deployments.map do |deployment|
      action, time = descriptions.fetch(deployment['aria-describedby'])
      expect(deployment.text.strip).to eq('1')
      expect(deployment.at_css(".icon-#{icons.fetch(action)}[aria-hidden='true']")).not_to be_nil
      occurred = Time.iso8601(time)
      elapsed = Float(deployment['style'][/--deployment-time-position: ([^%]+)%/, 1])
      expect(elapsed).to be_within(1e-9).of(100 * (occurred - start) / (finish - start))
      position = Float(deployment['style'][/--deployment-position: ([^%]+)%/, 1])
      bucket = buckets[(position * buckets.length / 100).floor]
      expect(Time.iso8601(bucket['data-start'])...Time.iso8601(bucket['data-end'])).to cover(occurred)
      occurred
    end
    expect(occurrences).to eq(occurrences.sort)
    true
  end
end

RSpec::Matchers.define :show_runtime_reading do |chart, start, reading|
  match(notify_expectation_failures: true) do |response|
    runtime = Nokogiri::HTML5(response.body).at_css('.metrics-runtime')
    label = MetricsView.bucket_at(runtime, chart, start)['aria-label']
    expect(label.split(' · ').drop(1).join(' · ')).to eq(reading)
    true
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
      expect(chart.at_css('figcaption h4').text.strip).to eq(heading.text.strip)
      expect(heading.text.strip).to eq(chart['aria-label'].sub(/ \(([^()]*)\)$/, ' \1'))
      expect(chart.css('figcaption h4 [title]')).to be_empty
      controls = chart.css('figcaption button[type=button][aria-pressed=true]')
      if chart['data-chart'] == 'metrics.latency' && chart.at_css('.metrics-bucket')
        expect(controls.map(&:text)).to eq(%w[p50 p95 p99])
        expect(chart.at_css('figcaption [role=group]')['aria-label']).not_to be_empty
      else
        expect(controls).to be_empty
      end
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
      expect(panel.css('figure')).to explain_metrics_charts
      labels = panel.css('figure').map { |chart| chart['aria-label'] }
      unit = panel['data-protocol'] == 'http' ? 'req/min' : 'calls/min'
      expect(labels).to eq(MetricsView::REQUEST_CHARTS.fetch(unit))
    end
    expect(results.at_css('[aria-labelledby="metrics.system-heading"] > summary > h2').text).to eq('System')
    expect(results.at_css('.metrics-runtime h3').text).to eq('Go runtime')
    expect(results.at_css('.metrics-filesystem')).to be_nil
    expect(results.css('.metrics-unit').map(&:text)).to include('MiB', 'count', 'alloc/min')
    results.css('h3').each { |heading| expect(heading['tabindex']).to eq('0') }
    results.css('.metrics-section > summary, h3').each do |heading|
      expect(heading['aria-description']).to match(/\S+\s+\S+/), "Expected guidance for #{heading.text.strip}"
    end
    true
  end
end

RSpec::Matchers.define :show_filesystem_metrics do |readings|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    system = Nokogiri::HTML5(response.body).at_css('[aria-labelledby="metrics.system-heading"]')
    expect(system.css('.metrics-panel h3').map(&:text)).to eq(['Go runtime', 'Filesystem'])
    panel = system.at_css('.metrics-filesystem')
    mounts = panel.css('.metrics-series-label').map(&:text)
    expect(mounts).to eq(readings.first.keys.drop(1))
    expect(panel.css('details')).to be_empty
    charts = panel.css('figure')
    expect(charts.map { |chart| chart['aria-label'].split(' (').first }).to eq(readings.map { |row| row.fetch('chart') })
    expect(charts).to explain_metrics_charts
    consumption = panel.at_css('[data-chart="metrics.filesystem_consumption"]')
    expect(consumption['aria-label']).to eq('Consumption (MiB/min)')
    expect(consumption.css('.metrics-bucket').last['data-note']).to eq('No samples')
    charts.zip(readings).each do |chart, row|
      series = mounts.map { |mount| row.fetch(mount) }
      readings_with_series = series.each_with_index.map { |reading, index| "##{index + 1} #{reading}" }
      expect(chart.css('.metrics-bucket').map { |bucket| bucket['aria-label'] })
        .to include(a_string_including(*readings_with_series)), "Missing the expected bucket in #{row.fetch('chart')}"
    end
    true
  end
end

RSpec::Matchers.define :show_unavailable_filesystem_utilization do |mount, start|
  match(notify_expectation_failures: true) do |response|
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    index = panel.css('.metrics-series-label').map(&:text).index(mount)
    expect(index).not_to be_nil
    bucket = MetricsView.bucket_at(panel, 'filesystem_utilization', start)
    expect(bucket).not_to be_nil
    expect(bucket['aria-label'].split(' · ')).to include("##{index + 1} Value unavailable")
    true
  end
end

RSpec::Matchers.define :show_filesystem_instance do |instance|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    page = Nokogiri::HTML5(response.body)
    panel = page.at_css('.metrics-filesystem')
    expect(page.at_css('#instance')['value']).to eq(instance)
    expect(panel.css('.metrics-series-label').map(&:text)).to eq(['/data'])
    expect(panel.css('[data-chart="metrics.filesystem_capacity"] button.metrics-bucket').map { |bucket| bucket['aria-label'] })
      .to include(a_string_including('#1 42 GiB'))
    true
  end
end

RSpec::Matchers.define :show_only_filesystem_mount do |legend, chart, reading|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    expect(panel).not_to be_nil, 'Expected a Filesystem panel for the retained mount'
    expect(panel.css('.metrics-series-label').map(&:text)).to eq([legend])
    labels = panel.css("[data-chart='metrics.#{chart}'] .metrics-bucket").map { |bucket| bucket['aria-label'] }
    expect(labels).to include(a_string_including("#1 #{reading}"))
    true
  end
end

RSpec::Matchers.define :show_mount_reading do |chart, mount, start, reading|
  match(notify_expectation_failures: true) do |response|
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    index = panel.css('.metrics-series-label').map(&:text).index(mount)
    expect(index).not_to be_nil
    bucket = MetricsView.bucket_at(panel, chart, start)
    expect(bucket).not_to be_nil
    factor = chart == 'filesystem_consumption' ? 60 : 1
    expect(bucket.ancestors('figure').first['data-display-factor']).to eq(factor.to_s)
    value = bucket.css('span[data-value]')[index]
    if reading == 'gap'
      expect(value['data-value']).to eq('')
      expect(value['data-display']).to be_nil
    else
      expect(value['data-display']).to eq(reading)
      expect(Float(value['data-value'])).to eq(Float(reading.delete(',')) / factor)
    end
    true
  end
end

RSpec::Matchers.define :show_filesystem_rollout do |mount, handoff|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    panel = Nokogiri::HTML5(response.body).at_css('.metrics-filesystem')
    expect(panel.css('.metrics-series-label').map(&:text)).to eq([mount, '/work'])
    expect(panel.css('.metrics-series-legend a, .metrics-series-entry[aria-description], .metrics-series-entry[title]')).to be_empty
    available = panel.css('[data-chart="metrics.filesystem_available"] .metrics-bucket').map { |bucket| bucket['aria-label'] }
    expect(available).to include(a_string_including('#1 5 GiB'))
    readings = { 'capacity' => '42 GiB', 'available' => 'No samples', 'utilization' => 'Value unavailable', 'consumption' => 'No samples' }
    readings.each do |chart, reading|
      bucket = MetricsView.bucket_at(panel, "filesystem_#{chart}", handoff)
      expect(bucket['aria-label']).to include("#1 #{reading}")
    end
    true
  end
end

RSpec::Matchers.define :show_host_readings do |start, row|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    charts = Nokogiri::HTML5(response.body).css('.metrics-host > .metrics-charts > figure')
    expect(charts.map { |chart| chart['aria-label'] }).to eq(
      ['Process CPU (cores)', 'Host CPU (%)', 'Available RAM (GiB)', 'Network (MiB/min)']
    )
    expect(charts).to explain_metrics_charts
    charts.each do |chart|
      title = chart['aria-label'].split(' (').first
      bucket = chart.at_css(".metrics-bucket[data-start='#{Time.iso8601(start).utc.iso8601}']")
      expect(bucket['aria-label'].split(' · ').drop(1).join(' · ')).to eq(row.fetch(title))
    end
    true
  end
end

RSpec::Matchers.define :show_request_metrics do |start|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200), response.body
    page = Nokogiri::HTML5(response.body)
    %w[http grpc].each do |protocol|
      panel = page.at_css("[data-protocol='#{protocol}']")
      expect(panel.at_css('[data-chart="metrics.latency"]')['aria-label']).to eq('Duration (ms)')
      unit = protocol == 'http' ? 'req/min' : 'calls/min'
      expect(MetricsView.bucket_at(panel, 'traffic', start)['aria-label']).to end_with(" · 240 #{unit}")
      expect(MetricsView.bucket_at(panel, 'latency', start)['aria-label']).to end_with(' · p50 100 ms · p95 190 ms · p99 198 ms')
      failures = protocol == 'http' ? 'HTTP 4xx 0 req/min · HTTP 5xx 120 req/min' : 'gRPC non-OK 120 calls/min'
      expect(MetricsView.bucket_at(panel, 'non_success', start)['aria-label']).to end_with(" · #{failures}")
    end
    http = page.at_css('[data-protocol="http"]')
    expect(http.css('[data-chart="metrics.latency"] .metrics-bucket').map { |bucket| bucket['data-note'] }).to include('Value unavailable')
    runtime = page.at_css('section.metrics-runtime')
    expect(runtime.css('.metrics-series-legend')).to be_empty
    expect(runtime.css('details')).to be_empty
    expect(runtime.css('figure').to_h { |chart| [chart['data-chart'], chart.at_css('.metrics-unit').text] })
      .to eq('metrics.memory' => 'MiB', 'metrics.goroutines' => 'count',
             'metrics.allocations' => 'alloc/min', 'metrics.allocation_throughput' => 'MiB/min')
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    expect(allocations.css('.metrics-bucket').map { |bucket| bucket['aria-label'] })
      .to include(a_string_including('300 alloc/min'))
    true
  end
end

RSpec::Matchers.define :show_allocation_coverage do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    runtime = Nokogiri::HTML5(response.body).at_css('.metrics-runtime')
    allocations = runtime.at_css("[data-chart='metrics.allocations']")
    buckets = allocations.css('.metrics-bucket')
    expect(buckets.last['aria-label']).to include('480 alloc/min')
    expect(buckets.map { |bucket| bucket['data-note'] }).to include('Value unavailable')
    true
  end
end

RSpec::Matchers.define :show_runtime_overview do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    page = Nokogiri::HTML5(response.body)
    expect(MetricsView.instance_ids(page)).to match_array(%w[worker-a worker-b])
    runtime = page.at_css('.metrics-runtime')
    expect(runtime.css('.metrics-series-legend')).to be_empty
    expect(runtime.css('.metrics-bucket').map { |bucket| bucket.css('span[data-value]').length }.uniq).to eq([1])
    { 'memory' => '300', 'goroutines' => '12', 'allocations' => '5', 'allocation_throughput' => '6' }.each do |metric, value|
      readings = runtime.css("[data-chart='metrics.#{metric}'] .metrics-bucket span[data-value]")
      expect(readings.map { |reading| reading['data-value'] }).to include(value), "Expected #{value} for #{metric}"
    end
    allocations = runtime.at_css('[data-chart="metrics.allocations"]')
    expect(allocations.css('.metrics-bucket').last['aria-label']).to include('480 alloc/min', 'Partial coverage')
    throughput = runtime.at_css('[data-chart="metrics.allocation_throughput"]')
    expect(throughput.css('.metrics-bucket').map { |bucket| bucket['aria-label'] }).to include(a_string_including('360 MiB/min'))
    true
  end
end

RSpec::Matchers.define :explain_runtime_readings do |mode|
  match(notify_expectation_failures: true) do |response|
    page = Nokogiri::HTML5(response.body)
    charts = page.css('.metrics-runtime figure')
    expect(charts).to explain_metrics_charts
    expect(charts.map { |chart| chart['aria-label'] }).to eq(
      ['Memory used (MiB)', 'Goroutines (count)', 'Allocations (alloc/min)', 'Bytes allocated (MiB/min)']
    )
    runtime_hint = page.at_css('.metrics-runtime h3[tabindex="0"]')['aria-description']
    hints = charts.map { |chart| chart.at_css('.metrics-chart-heading')['aria-description'] }
    if mode == :overview
      expect(page.at_css('#instance')['value']).to be_empty
      expect(runtime_hint).to include('highest memory', 'Allocation rates are summed')
      expect(hints.values_at(0, 1)).to all(include('highest'))
      expect(hints[2]).to include('Sums per-instance heap allocation rates')
      expect(hints[3]).to include('Sums heap bytes allocated per minute')
    else
      expect(page.at_css('#instance')['value']).not_to be_empty
      expect(runtime_hint).to include('the selected instance')
      expect(hints).to all(match(/per instance|each instance/))
    end
    true
  end
end

RSpec::Matchers.define :show_precise_allocation_rates do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    buckets = results.css('[data-chart="metrics.allocations"] .metrics-bucket')
    expect(buckets.css('span[data-value]').map { |reading| reading['data-value'] }.reject(&:empty?)).to eq(%w[0.5 1 0])
    expect(buckets.flat_map { |bucket| bucket['title'].split(' · ') }.grep(%r{ alloc/min\z}))
      .to eq(['30 alloc/min', '60 alloc/min', '0 alloc/min'])
    true
  end
end

RSpec::Matchers.define :show_localized_allocation_rates do |labels|
  match(notify_expectation_failures: true) do |response|
    chart = Nokogiri::HTML5(response.body).at_css('[data-chart="metrics.allocations"]')
    readings = chart.css('.metrics-bucket span[data-value]:not([hidden])')
    expect(chart['data-display-factor']).to eq('60')
    expect(readings.map { |point| Float(point['data-value']) }).to eq([0.0000099999, 166.665, 12_345, 1.7976e308])
    unit = chart['data-reading-suffix']
    expect(chart['data-upper-display-bound']).to eq(labels.last)
    readings.zip(labels).each do |point, label|
      expect(point['data-display']).to eq(label)
      expect(point.parent['title']).to end_with(" · #{label}#{unit}")
      expect(point.parent['aria-label']).to end_with(" · #{label}#{unit}")
    end
    true
  end
end

RSpec::Matchers.define :suggest_exact_metric_instance do |instance|
  match(notify_expectation_failures: true) do |response|
    page = Nokogiri::HTML5(response.body)
    expect(MetricsView.instance_ids(page)).to eq([instance])
    expect(page.at_css('#instance')['value']).to eq(instance)
    true
  end
end

RSpec::Matchers.define :suggest_reporting_instances do |range|
  match(notify_expectation_failures: true) do |response|
    expected = %w[worker-a worker-b]
    expected << 'worker-allocations-0001' if range == 'rolling'
    expect(response).to suggest_instances(expected)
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
    expect(response).to explain_runtime_readings(:instance)
    true
  end
end

RSpec::Matchers.define :show_cleared_metric_instance do |previous|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    page = Nokogiri::HTML5(response.body)
    original = Nokogiri::HTML5(previous.body)
    expect(page.at_css('#instance')['value']).to be_empty
    %w[data-service data-protocol data-start-time data-end-time].each do |attribute|
      expect(page.at_css('#results')[attribute]).to eq(original.at_css('#results')[attribute])
    end
    expect(response).to explain_runtime_readings(:overview)
    true
  end
end

RSpec::Matchers.define :show_client_metric_readings do |expected|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    sections = results.xpath('./details[@open][not(@name)]/summary/h2')
    expect(sections.map(&:text)).to eq(%w[Inbound Outbound System])
    panels = results.css('[aria-labelledby="metrics.outbound-heading"] .metrics-panel')
    panel = panels.find { |section| section.at_css('h3').text == expected.fetch('client') }
    expect(panel).not_to be_nil
    expect(panel.css('figure')).to explain_metrics_charts
    charts = panel.css('figure').first(4).map do |chart|
      values = chart.css('.metrics-bucket').last['aria-label'].split(' · ').drop(1)
      [chart['aria-label'], values]
    end
    expected_charts = [
      ['Operation rate (ops/min)', ["#{expected.fetch('ops/min')} ops/min"]],
      ['Error share (%)', [expected.fetch('error share')]],
      ['Duration (ms)', %w[p50 p95 p99].map { |p| "#{p} #{expected.fetch("#{p} ms")} ms" }],
      ['Failed operations (ops/min)', ["#{expected.fetch('failures/min')} ops/min"]]
    ]
    expect(charts).to eq(expected_charts)
    true
  end
end

RSpec::Matchers.define :show_pool_metric_readings do |expected|
  match(notify_expectation_failures: true) do |response|
    client = expected.fetch('client').downcase
    panel = Nokogiri::HTML5(response.body).at_css("[aria-labelledby='metrics.#{client}-heading']")
    expect(panel).not_to be_nil
    expect(panel.css('details')).to be_empty
    charts = panel.xpath('./div/figure').drop(4)
    expect(charts).to explain_metrics_charts
    last = client == 'sql' ? 'Pool utilization (%)' : 'Pool timeouts (timeouts/min)'
    expect(charts.map { |chart| chart['aria-label'] }).to eq(
      ['Open connections (connections)', 'Connection waits (waits/min)', 'Average wait (ms)', last]
    )
    states = %w[total idle].map { |state| "#{state.capitalize} #{expected.fetch(state)} connections" }
    readings = [
      states + ["In use #{expected.fetch('in use')} connections"],
      ["#{expected.fetch('waits/min')} waits/min"], [expected.fetch('average wait')], [expected.fetch('utilization or timeouts')]
    ]
    charts.zip(readings).each do |chart, values|
      expect(chart.css('.metrics-bucket').map { |bucket| bucket['aria-label'] }).to include(a_string_including(*values))
    end
    true
  end
end

RSpec::Matchers.define :show_pool_bucket do |client, title, start, reading|
  match(notify_expectation_failures: true) do |response|
    panel = Nokogiri::HTML5(response.body).at_css("[aria-labelledby='metrics.#{client.downcase}-heading']")
    expect(panel).not_to be_nil
    chart = panel.css('figure').find { |figure| figure['aria-label'].split(' (').first == title }
    expect(chart).not_to be_nil
    bucket = chart.at_css("[data-start='#{Time.iso8601(start).utc.iso8601}']")
    expect(bucket).not_to be_nil
    expect(bucket['aria-label'].split(' · ').drop(1).join(' · ')).to eq(reading)
    true
  end
end

RSpec::Matchers.define :show_sql_pool_without_operations do |connections|
  match(notify_expectation_failures: true) do |response|
    sql = Nokogiri::HTML5(response.body).at_css('[aria-labelledby="metrics.sql-heading"]')
    expect(sql).not_to be_nil
    figures = sql.xpath('./div/figure')
    expect(figures.length).to eq(8)
    charts = figures.first(4)
    expect(charts.map { |chart| chart['aria-label'] }).to eq(MetricsView::REQUEST_CHARTS.fetch('ops/min'))
    expect(charts).to explain_metrics_charts
    charts.each do |chart|
      expect(chart.text).not_to include('No samples')
      bucket = chart.at_css('a.metrics-bucket[href]')
      expect(bucket['aria-label']).to eq("#{bucket['data-start']} – #{bucket['data-end']} · No samples")
      expect(bucket.css('[data-value]:not([hidden])')).to be_empty
    end
    label = figures[4].at_css('.metrics-bucket')['aria-label']
    expect(label.split(' · ').drop(1)).to eq(["Total #{connections} connections", "Idle #{connections} connections", 'Partial coverage'])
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
    expect(results.xpath('./details[@open]/summary/h2').map(&:text)).to eq(%w[Outbound System])
    panels = outbound.css('.metrics-panel')
    expect(panels.map { |panel| panel.at_css('h3').text }).to eq(readings.map { |row| row.fetch('client') })
    panels.zip(readings).each do |panel, row|
      unit = row.fetch('unit')
      charts = panel.css('figure')
      expect(charts.map { |chart| chart['aria-label'] })
        .to eq(MetricsView::REQUEST_CHARTS.fetch(unit))
      expect(charts).to explain_metrics_charts
      charts.zip(['traffic', 'error share', 'duration', 'failure volume']).each do |chart, measure|
        buckets = chart.css('.metrics-bucket').map { |bucket| bucket['aria-label'].split(' · ').drop(1) }
        expect(buckets).to include(a_collection_including(*row.fetch(measure).split(' · ')))
      end
    end
    true
  end
end

RSpec::Matchers.define :show_idle_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    %w[http grpc].each do |protocol|
      rate = MetricsView.chart(response, protocol, 'traffic').at_css('.metrics-bucket:has([data-value="0"])')
      expect(rate).not_to be_nil
      expect(rate['data-coverage']).to eq('')
      selector = %(.metrics-bucket[data-start="#{rate['data-start']}"])
      failures = MetricsView.chart(response, protocol, 'non_success').at_css(selector)
      zeroes = protocol == 'http' ? %w[0 0] : ['0']
      expect(failures.css('span[data-value]').map { |reading| reading['data-value'] }).to eq(zeroes)
      percentage = MetricsView.chart(response, protocol, 'error_share').at_css(selector)
      duration = MetricsView.chart(response, protocol, 'latency').at_css(selector)
      expect(percentage.css('span[data-value]:not([hidden])').map { |reading| reading['data-value'] }).to eq(zeroes)
      expect(duration.css('span[data-value]').map { |reading| reading['data-value'] }).to eq(['', '', ''])
      [percentage, duration].each do |bucket|
        expect(bucket['data-note']).to eq('No requests')
        expect(bucket['aria-label'].split(' · ').drop(1)).to eq(['No requests'])
        expect(bucket.css('[data-display]')).to be_empty
      end
    end
    true
  end
end

RSpec::Matchers.define :show_instance_request_metrics do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(MetricsView.bucket_labels(response, 'http', 'traffic')).to include(a_string_including('120 req/min'))
    expect(MetricsView.bucket_labels(response, 'http', 'non_success')).to include(a_string_including('HTTP 5xx 0'))
    expect(response).to suggest_reporting_instances('fixed')
    true
  end
end

RSpec::Matchers.define :show_metrics_goroutine_coverage do
  match(notify_expectation_failures: true) do |response|
    chart = Nokogiri::HTML5(response.body).at_css("[data-chart='metrics.goroutines']")
    expect(chart.css('a.metrics-bucket').map { |bucket| bucket['aria-label'] }).to include(a_string_including('0 goroutines'))
    expect(chart.css('.metrics-bucket').map { |bucket| bucket['data-note'] }).to include('Stale sample')
    expect(chart.css('.metrics-bucket').last['data-note']).to eq('No samples')
    expect(chart.text).not_to include('No samples')
    true
  end
end

RSpec::Matchers.define :show_allocation_rates_with_gap do
  match(notify_expectation_failures: true) do |response|
    chart = Nokogiri::HTML5(response.body).at_css("[data-chart='metrics.allocations']")
    buckets = chart.css('a.metrics-bucket')[1, 4]
    expect(buckets.map { |bucket| bucket['aria-label'].split(' · ')[1] })
      .to eq(['0.5 alloc/min', '0.5 alloc/min', 'No samples', '0 alloc/min'])
    true
  end
end

RSpec::Matchers.define :show_inspectable_metric_gaps do
  match(notify_expectation_failures: true) do |response|
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results.text).not_to include('No samples')
    allocations = results.at_css("[data-chart='metrics.allocations']")
    expect(allocations.css('.metrics-bucket [data-value]:not([hidden])')).not_to be_empty
    memory = results.at_css("[data-chart='metrics.memory']")
    expect(memory.css('.metrics-bucket [data-value]:not([hidden])')).to be_empty
    [allocations, memory].each do |chart|
      gap = chart.css('.metrics-bucket').last
      expect(gap['data-coverage']).to eq('metrics.no_samples')
      expect(gap['aria-label']).to eq("#{gap['data-start']} – #{gap['data-end']} · No samples")
      expect(gap['title']).to eq(gap['aria-label'])
    end
    true
  end
end

RSpec::Matchers.define :show_empty_metrics_selection do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    page = Nokogiri::HTML5(response.body)
    expect(page.at_css('#metrics-filters select[name=service]')).not_to be_nil
    results = page.at_css('#results')
    expect(results.css('[role=status]').map { |status| status.text.strip }).to eq(['No metrics for this service and time range.'])
    expect(results.css('figure')).to be_empty
    true
  end
end

RSpec::Matchers.define :show_metric_intervals do |minutes, seconds|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    start = Time.iso8601(results['data-start-time'])
    finish = Time.iso8601(results['data-end-time'])
    expect(finish - start).to eq(minutes * 60)

    boundaries = [start]
    next_boundary = Time.at((start.to_i.div(seconds) + 1) * seconds)
    while next_boundary < finish
      boundaries << next_boundary
      next_boundary += seconds
    end
    boundaries << finish
    expected = boundaries.each_cons(2).map { |first, last| [first, last, (last.to_r - first.to_r) * 1_000_000_000] }

    plots = results.css('.metrics-plot')
    expect(plots).not_to be_empty
    plots.each do |plot|
      intervals = plot.css('a.metrics-bucket').map do |link|
        duration = Integer(link['style'][/--bucket-duration: (\d+)/, 1])
        [Time.iso8601(link['data-start']), Time.iso8601(link['data-end']), duration]
      end
      expect(intervals).to eq(expected)
    end
    true
  end
end

RSpec::Matchers.define :show_bounded_metrics_charts do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    plots = document.css('.metrics-plot')
    expect(plots).not_to be_empty
    plots.each do |plot|
      expect(plot.css('a.metrics-bucket').length).to be_between(1, 60)
      expect(plot.at_css('.metrics-bucket-popup[hidden][aria-hidden="true"]')).not_to be_nil
    end
    axes = plots.map { |plot| plot.css('a').map { |link| [link['data-start'], link['data-end']] } }
    expect(axes.uniq.length).to eq(1)
    true
  end
end

RSpec::Matchers.define :show_empty_metrics_charts do |uri|
  match(notify_expectation_failures: true) do |results|
    protocol = URI.decode_www_form(uri.query.to_s).to_h.fetch('protocol', 'http')
    expect(results.css('.metrics-panel[data-protocol]').map { |panel| panel['data-protocol'] }).to eq([protocol])
    expect(results.css('figure[data-chart]').length).to eq(8)
    expect(results.css('.metrics-runtime figure[data-chart]').length).to eq(4)
    results.css('.metrics-chart').each do |chart|
      expect(chart.css('.metrics-bucket, [data-value]')).to be_empty
      expect(chart.css('.metrics-axis time').map { |time| time['datetime'] }).to eq([results['data-start-time'], results['data-end-time']])
    end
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
    expect(traffic.text.strip).to start_with(MetricsView::REQUEST_RATES.fetch(language))
    expect(traffic['aria-description']).to include(MetricsView::TRAFFIC_HINTS.fetch(language))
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
    expect(errors[1]['aria-label']).to include('60 ops/min')
    expect(errors[1]['aria-label']).not_to include('Partial coverage')
    percentages = buckets.call('error_share')
    expect(percentages[2]['data-note']).to eq('Value unavailable')
    expect(percentages.last['data-note']).to eq('Partial coverage')
    expect(percentages.to_a.values_at(2, 3).map { |bucket| bucket.at_css('span')['data-value'] }).to all(be_empty)
    expect(percentages[1]['aria-label']).to include('25 %')
    expect(buckets.call('operations')[2].at_css('span')['data-value']).to eq('2')
    expect(buckets.call('latency')[2]['aria-label']).to include('p50 7.5 ms')
    true
  end
end

RSpec::Matchers.define :show_selected_metric_bucket do |original|
  match(notify_expectation_failures: true) do |response|
    before = Nokogiri::HTML5(original.body)
    button = before.at_css('.metrics-runtime .metrics-bucket[data-coverage=""]')
    instance = before.at_css('#instance')['value']
    expect(instance).to eq('worker-a')
    before.css('.metrics-bucket').each do |control|
      expect(control.to_html).not_to include(instance)
      form = before.at_css("form##{control['form']}")
      expect(form.at_css('input[name=instance]')['value']).to eq(instance)
      expect(form.at_css('input[name=protocol]')&.[]('value')).to eq(control.ancestors('.metrics-panel').first['data-protocol'])
    end
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5(response.body).at_css('#results')
    expect(results['data-start-time']).to eq(button['data-start'])
    expect(results['data-end-time']).to eq(button['data-end'])
    expect(results['data-instance']).to eq(instance)
    expect(results.css('.metrics-runtime .metrics-bucket[data-coverage=""]')).not_to be_empty
    true
  end
end
