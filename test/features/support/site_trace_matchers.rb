# frozen_string_literal: true

RSpec::Matchers.define :show_trace_view do |layout, language, status|
  match do |response|
    root = Nokogiri::HTML5(response.body).at_css('#results')
    vary = response.headers.fetch(:vary, '').downcase
    correct_type = response.headers.fetch(:content_type).start_with?('text/html')
    correct_layout = if layout == 'full'
                       response.body.start_with?('<!doctype html>')
                     else
                       response.headers[:einblick_view] == 'traces-results' && !response.body.include?('<!doctype html>')
                     end
    response.code == status && response.headers[:content_language] == language && vary.include?('accept-language') &&
      correct_type && correct_layout && root&.[]('lang') == language
  end
end

RSpec::Matchers.define :show_trace_heading do |heading|
  match { |response| Nokogiri::HTML5(response.body).at_css('#trace-heading')&.text == heading }
end

RSpec::Matchers.define :show_sql_trace_badge do |scope|
  match do |response|
    badge = Nokogiri::HTML5(response.body).at_css('.trace-row .trace-protocol[data-protocol="SQL"]')
    badge&.text == 'SQL' && badge['title'] == scope
  end
end

RSpec::Matchers.define :show_trace_spans do |spans|
  match do |response|
    inspector = Nokogiri::HTML5(response.body).at_css('.trace-inspector')
    rows = inspector.css('.trace-span')
    rows.map { |row| row['data-span-id'] } == spans.map { |span| span.span_id.unpack1('H*') } &&
      rows.all? { |row| row.at_css('summary .trace-span-bar')['style'].include?('inline-size:') }
  end
end

RSpec::Matchers.define :share_trace_details do
  match(notify_expectation_failures: true) do |response|
    inspector = Nokogiri::HTML5(response.body).at_css('.trace-inspector')
    spans = inspector.css('.trace-span')
    resources = inspector.css('.log-resource').map { |fields| fields.parent['id'] }
    scopes = inspector.css('.log-scope').map { |fields| fields.parent['id'] }
    expect(resources).to match_array(spans.map { |span| span['data-resource-id'] }.uniq)
    expect(scopes).to match_array(spans.filter_map { |span| span['data-scope-id'] }.uniq)
    expect(inspector.css('.related-logs').size).to eq(1)
  end
end

RSpec::Matchers.define :show_waterfall_depths do |depths|
  match do |response|
    rows = Nokogiri::HTML5(response.body).css('.trace-span-row')
    rows.map { |row| row['style'] } == depths.map { |depth| "--span-depth:#{depth}" }
  end
end

RSpec::Matchers.define :show_startup_migration_waterfall do
  match(notify_expectation_failures: true) do |response|
    page = Nokogiri::HTML5(response.body)
    inspector = page.at_css('.trace-inspector')
    spans = inspector.css('.trace-span')
    roots = spans.select { |span| span['data-parent-id'].empty? }
    expect(roots.map { |span| span.at_css('summary strong').text }).to eq(['sql.duckdb.migrate'])
    scope = inspector.at_css("##{roots.first['data-scope-id']} .log-scope dd")
    expect(scope.text).to eq('github.com/alexfalkowski/einblick/duckdb/migrate')
    expect(page.at_css(".trace-row-context span[title='#{scope.text}']")).to have_attributes(text: 'migrate')

    children = spans.select { |span| span['data-parent-id'] == roots.first['data-span-id'] }
    expect(children.map { |span| span.at_css('summary strong').text }).to include('sql.conn.query', 'sql.rows')
  end
end

RSpec::Matchers.define :show_backup_waterfall do
  match(notify_expectation_failures: true) do |response|
    page = Nokogiri::HTML5(response.body)
    inspector = page.at_css('.trace-inspector')
    spans = inspector.css('.trace-span')
    roots = spans.select { |span| span['data-parent-id'].empty? }
    expect(roots.map { |span| span.at_css('summary strong').text }).to eq(['sql.duckdb.backup'])
    scope = inspector.at_css("##{roots.first['data-scope-id']} .log-scope dd")
    expect(scope.text).to eq('github.com/alexfalkowski/einblick/duckdb/backup')
    expect(page.at_css(".trace-row-context span[title='#{scope.text}']")).to have_attributes(text: 'backup')

    children = spans.select { |span| span['data-parent-id'] == roots.first['data-span-id'] }
    expect(children.map { |span| span.at_css('summary strong').text }).to include('sql.tx.commit')
    statements = children.flat_map { |span| span.css('.log-attributes dd').map(&:text) }
    expect(statements).to include(a_string_starting_with('COPY FROM DATABASE '))
  end
end

RSpec::Matchers.define :mark_missing_parents do |indexes|
  match do |response|
    rows = Nokogiri::HTML5(response.body).css('.trace-span')
    rows.filter_map.with_index { |row, i| i if row.at_css('.trace-parent-missing') } == indexes.map { |index| index - 1 }
  end
end

RSpec::Matchers.define :show_escaped_trace_content do |operation|
  match do |response|
    inspector = Nokogiri::HTML5(response.body).at_css('.trace-inspector')
    inspector.at_css('script').nil? && inspector.at_css('summary strong').text == operation &&
      inspector.at_css('.trace-events li').text == 'fixture event' && inspector.css('pre').empty?
  end
end

RSpec::Matchers.define :show_waterfall_ticks do |ticks|
  match { |response| Nokogiri::HTML5(response.body).css('.trace-axis-ticks > span').map(&:text) == ticks }
end

RSpec::Matchers.define :show_span_details do |span, resource|
  match(notify_expectation_failures: true) do |response|
    inspector = Nokogiri::HTML5(response.body).at_css('.trace-inspector')
    row = inspector.at_css('.trace-span')
    expect(row.at_css('.span-status')['data-status']).to eq(span.status.code.to_s)
    duration = span.end_time_unix_nano - span.start_time_unix_nano
    expect(row.at_css('.result-duration')['title']).to eq("#{duration} ns")
    detail = row.at_css('.trace-span-detail')
    request_id = span.attributes.find { |attribute| attribute.key == 'request.id' }.value.string_value
    expect(LogView.fields(detail.at_css('.log-attributes')).fetch('request.id').text).to eq(request_id)
    source, scope = detail.css('.log-source a').map { |link| inspector.at_css(link['href']) }
    expect([source['id'], scope['id']]).to eq([row['data-resource-id'], row['data-scope-id']])
    expect(source.at_css('dt[aria-description="service.name"] + dd').text).to eq('e01-client')
    expect(scope.at_css('.log-scope dd').text).to eq(resource.scope_spans.first.scope.name)
    timing = detail.at_css('.log-timing')
    expect(timing.css('time').map { |time| LogView.timestamp(time) }).to eq([span.start_time_unix_nano, span.end_time_unix_nano])
    expect(timing.css('.log-id').map(&:text)).to eq([span.trace_id, span.span_id].map { |id| id.unpack1('H*') })
  end
end

RSpec::Matchers.define :apply_trace_range do |range|
  match do |response|
    results = Nokogiri::HTML5(response.body).at_css('#results')
    %w[start end].all? { |bound| Time.iso8601(results["data-#{bound}-time"]) == Time.iso8601(range["#{bound}_time"]) }
  end
end

RSpec::Matchers.define :apply_recent_trace_range do |window, seconds|
  match do |response|
    results = Nokogiri::HTML5(response.body).at_css('#results')
    start_time = Time.iso8601(results['data-start-time'])
    end_time = Time.iso8601(results['data-end-time'])
    values = URI.decode_www_form(URI(results['data-query-url']).query).to_h
    end_time - start_time == seconds && (Time.now.utc - end_time).abs < 3 && values == { 'window' => window }
  end
end

RSpec::Matchers.define :have_trace_log_results do |range, filters|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    results = document.at_css('#results')
    values = URI.decode_www_form(URI(results['data-query-url']).query).to_h
    document.at_css('.log-row') && values >= filters &&
      %w[start_time end_time].all? { |bound| Time.iso8601(values[bound]) == Time.iso8601(range[bound]) }
  end
end

RSpec::Matchers.define :show_trace_timeout do |message|
  match { |response| Nokogiri::HTML5(response.body).at_css('.query-alert p')&.text == message }
end

RSpec::Matchers.define :show_query_tab do |view, service|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    option = document.at_css('select[name=service] option[selected]')
    tab = document.at_css('.query-navigation [aria-current=page]')
    option&.[]('value') == service && tab['data-view'] == view
  end
end

RSpec::Matchers.define :show_service_results do |service|
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5(response.body)
    select = document.at_css('select[name=service]')
    expect(response.code).to eq(200)
    services = %w[e01-peer e01-client abgleich bezeichner einblick standort web]
    expect(select.css('option').map { |option| option['value'] }).to eq([''] + services)
    expect(select.at_css('option').text).to eq('All services')
    expect(select.at_css('option[selected]')['value']).to eq(service)
    expect(document.css('#results td.service').map(&:text).uniq).to eq([service])
  end
end

RSpec::Matchers.define :explain_unavailable_trace_search do |message|
  match do |response|
    results = Nokogiri::HTML5(response.body).at_css('#results')
    results.at_css('[role=status]')&.text == message && !results.key?('data-activity-url')
  end
end

RSpec::Matchers.define :show_trace_row_without_activity do |service|
  match do |response|
    results = Nokogiri::HTML5(response.body).at_css('#results')
    results.css('.trace-row .service').map(&:text) == [service] && results.at_css('.activity-summary').nil? &&
      URI(results['data-activity-url']).path == '/traces/activity'
  end
end

RSpec::Matchers.define :show_trace_sampling_notice do
  match do |response|
    document = Nokogiri::HTML5(response.body)
    notice = document.at_css('#trace-sampling[tabindex="0"]')
    notice&.text == 'Sampling' &&
      notice['aria-description'] == 'Results and activity include only traces Einblick received. Upstream sampling can omit requests.'
  end
end

RSpec::Matchers.define :count_distinct_trace_activity do |count|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    chart = document.at_css('.activity-summary')
    bars = chart.css('.activity-bar')
    bars.sum { |bar| Integer(bar['data-count']) } == count &&
      chart['data-total-label'] == (count == 1 ? '1 match' : "#{count} matches") && chart['data-bucket-format'].end_with?('traces')
  end
end

RSpec::Matchers.define :show_same_trace_page_and_activity do |page, activity|
  match(notify_expectation_failures: true) do |response|
    refresh = Nokogiri::HTML5(response.body)
    first_page = Nokogiri::HTML5(page.body)
    chart = Nokogiri::HTML5(activity.body)
    trace_links = '#results .trace-row a.open-trace'
    expect(refresh.css(trace_links).map { |link| link['href'] }).to eq(first_page.css(trace_links).map { |link| link['href'] })
    expect(refresh.at_css('#results a.next')['href']).to eq(first_page.at_css('#results a.next')['href'])
    expect(refresh.css('.activity-bar').map { |bar| bar['data-count'] }).to eq(chart.css('.activity-bar').map { |bar| bar['data-count'] })
  end
end

RSpec::Matchers.define :show_rolling_trace_controls do |window|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    document.at_css("button[name=window][value='#{window}']")['aria-pressed'] == 'true' &&
      document.at_css('#custom-dates').key?('hidden')
  end
end

RSpec::Matchers.define :apply_same_trace_range do |first|
  match do |response|
    first_bounds = Nokogiri::HTML5(first.body).at_css('#results')
    last_bounds = Nokogiri::HTML5(response.body).at_css('#results')
    %w[data-start-time data-end-time].all? { |bound| first_bounds[bound] == last_bounds[bound] }
  end
end

RSpec::Matchers.define :keep_trace_search_under_lookup do
  match do |response|
    page = Nokogiri::HTML5(response.body)
    page.at_css('#results .trace-row') && page.at_css('[data-initial-trace] .trace-inspector') &&
      page.at_css('#trace-id')['value'].empty?
  end
end

RSpec::Matchers.define :show_filtered_trace_status do |status|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    document.at_css('#trace-status option[selected]')['value'] == status &&
      document.css('.trace-row').map { |row| row['data-status'] } == [status]
  end
end

RSpec::Matchers.define :explain_unset_span_status do
  match do |response|
    badge = Nokogiri::HTML5(response.body).at_css('.trace-row .span-status[tabindex="0"]:not([title])')
    badge&.[]('aria-description') == 'OpenTelemetry’s default span status. Instrumentation commonly leaves it unset on success.'
  end
end

RSpec::Matchers.define :show_trace_duration_results do |duration, count|
  match do |response|
    document = Nokogiri::HTML5(response.body)
    response.code == 200 && document.at_css('input[name=min_duration]')['value'] == duration &&
      document.css('.trace-row').length == count
  end
end

RSpec::Matchers.define :share_trace_links_with_duration do |duration|
  match(notify_expectation_failures: true) do |responses|
    links = responses.map do |response|
      expect(response.code).to eq(200)
      Nokogiri::HTML5(response.body).css('.trace-row .open-trace').map { |link| link['href'] }
    end
    expect(links.first.uniq.size).to eq(2)
    expect(links.last).to eq(links.first)
    links.first.each do |href|
      expect(URI.decode_www_form(URI(href).query).to_h.fetch('min_duration')).to eq(duration)
    end
  end
end

RSpec::Matchers.define :link_trace_context do |trace_id, range|
  match(notify_expectation_failures: true) do |response|
    inspector = Nokogiri::HTML5(response.body).at_css('.trace-inspector')
    permalink = URI(inspector['data-trace-url'])
    related = URI(inspector.at_css('.related-logs')['href'])
    expect([permalink.path, related.path]).to eq(%w[/traces /logs])
    [permalink, related].each do |link|
      expect(URI.decode_www_form(link.query).to_h).to eq(range.merge('trace_id' => trace_id))
    end
    true
  end
end
