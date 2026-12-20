# frozen_string_literal: true

module LogView
  LABELS = {
    'en' => {
      title: 'Logs · Einblick', heading: 'Logs', service: 'Service', submit: 'Search', reset: 'Reset', searching: 'Searching…',
      results: 'Log query results', message: 'Message', duration: 'Duration', empty: 'No matches',
      unavailable: 'Log storage is unavailable',
      structured: 'Structured message', no_message: 'No message',
      timing: 'Timing and IDs', time_range: 'Time range', retry: 'Try again',
      message_hint: 'Search by message text', trace_id_hint: 'Search by exact trace ID',
      'broken link': 'This search link couldn’t be opened.', open_logs: 'Open Logs',
      related_logs: 'Find related logs', details: 'Log details', close_details: 'Close details',
      auto_refresh: 'Auto-refresh', refresh_off: 'Off',
      custom: 'Custom', activity: 'Log activity', activity_interval: '1s buckets',
      activity_interval_detail: 'Each bar counts matches. Drag to search a range, or use ' \
                                'the arrow keys to move, Shift+arrow to extend, and Enter to search.',
      'dates out of order': 'End time must be after start time.', 'wide date range': 'This time range exceeds the search limit.',
      'invalid dates': 'Enter a valid start and end time.', 'invalid filter': 'Check the search filters and try again.'
    },
    'de' => {
      title: 'Protokolle · Einblick', heading: 'Protokolle', service: 'Dienst', submit: 'Suchen', reset: 'Zurücksetzen',
      searching: 'Suche läuft …', results: 'Ergebnisse der Protokollabfrage', message: 'Meldung', duration: 'Dauer',
      empty: 'Keine Treffer',
      unavailable: 'Der Protokollspeicher ist nicht verfügbar', structured: 'Strukturierte Meldung',
      no_message: 'Keine Meldung', timing: 'Zeitangaben und IDs',
      time_range: 'Zeitraum', retry: 'Erneut versuchen',
      message_hint: 'Nach Meldungstext suchen', trace_id_hint: 'Nach exakter Trace-ID suchen',
      'dates out of order': 'Das Ende muss nach dem Beginn liegen.', related_logs: 'Zugehörige Protokolle finden',
      details: 'Protokolldetails', close_details: 'Details schließen',
      auto_refresh: 'Automatisch aktualisieren', refresh_off: 'Aus',
      custom: 'Benutzerdefiniert', activity: 'Protokollaktivität', activity_interval: '1 s pro Balken',
      activity_interval_detail: 'Jeder Balken zählt Treffer. Ziehe, um einen Zeitraum zu wählen, oder nutze die Pfeiltasten. Mit ' \
                                'Umschalt+Pfeiltaste erweiterst du die Auswahl, mit Eingabe startest du die Suche.'
    },
    'es' => {
      title: 'Registros · Einblick', heading: 'Registros', service: 'Servicio', submit: 'Buscar', reset: 'Restablecer',
      searching: 'Buscando…', results: 'Resultados de la consulta de registros', message: 'Mensaje', duration: 'Duración',
      empty: 'Sin coincidencias',
      structured: 'Mensaje estructurado',
      no_message: 'Sin mensaje', timing: 'Tiempos e identificadores',
      time_range: 'Intervalo', retry: 'Volver a intentar',
      message_hint: 'Buscar por texto del mensaje', trace_id_hint: 'Buscar por ID de traza exacto',
      'broken link': 'No se pudo abrir este enlace de búsqueda.', open_logs: 'Abrir registros',
      related_logs: 'Buscar registros relacionados', details: 'Detalles del registro', close_details: 'Cerrar detalles',
      auto_refresh: 'Actualización automática', refresh_off: 'Desactivada',
      custom: 'Personalizado', activity: 'Actividad de registros', activity_interval: 'Intervalos de 1 s',
      activity_interval_detail: 'Cada barra cuenta coincidencias. Arrastra para elegir un intervalo o usa las flechas. ' \
                                'Mayús+flecha amplía la selección e Intro inicia la búsqueda.'
    }
  }.freeze

  def self.rows(response)
    Nokogiri::HTML5.fragment(response.body).css('#results tbody .log-row')
  end

  def self.inspector(row)
    id = row.at_css('summary')['aria-controls']
    row.next_element.at_css("##{id}")
  end

  def self.fields(section)
    section.at_css('dl').element_children.each_slice(2).to_h { |label, value| [label.text.strip, value] }
  end

  def self.timestamp(time)
    Time.iso8601(time['datetime']).to_r * 1_000_000_000
  end

  def self.query_url(response, layout)
    path = if layout == 'full'
             Nokogiri::HTML5(response.body).at_css('#results')['data-query-url']
           else
             response.headers.fetch(:hx_push_url)
           end
    URI.parse(path)
  end
end

RSpec::Matchers.define :show_site_version do |version, language|
  match(notify_expectation_failures: true) do |document|
    displayed_version = case version
                        when '', '(devel)', 'development'
                          { 'en' => '(development)', 'de' => '(Entwicklung)', 'es' => '(desarrollo)' }.fetch(language)
                        when /\A[0-9]/
                          "v#{version}"
                        else
                          version
                        end
    expect(document.at_css('header .site-version')&.text&.strip).to eq(displayed_version)
    expect(document.at_css('body > footer')).to be_nil
  end
end

RSpec::Matchers.define :show_log_view do |layout, language, status|
  match(notify_expectation_failures: true) do |response|
    labels = LogView::LABELS.fetch(language)
    expect(response.code).to eq(status)
    expect(response.headers[:content_type]).to eq('text/html; charset=utf-8')
    expect(response.headers[:content_language]).to eq(language)
    expect(response.headers[:vary].split(',').map { |value| value.strip.downcase }).to include('accept-language')
    expect(response.headers[:cache_control]).to eq('no-store')
    if layout == 'full'
      expect(response.headers[:einblick_view]).to be_nil
      document = Nokogiri::HTML5(response.body)
      expect(document).to show_full_log_layout(language, labels, status)
      expect(document).to show_site_version(response.headers.fetch(:service_version), language)
    else
      expect(response.headers[:einblick_view]).to eq('logs-results')
      document = Nokogiri::HTML5.fragment(response.body)
      expect(document.element_children.map(&:name)).to eq(['section'])
    end
    results = document.at_css('#results')
    expect(results['lang']).to eq(language)
    expect(results['aria-label']).to eq(labels.fetch(:results))
    expect(results).to show_log_results(labels) if results.at_css('table')
    true
  end
end

RSpec::Matchers.define :show_http_error_page do |code, heading, language, action, href|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(code)
    expect(response.headers).to include(content_type: 'text/html; charset=utf-8', content_language: language,
                                        cache_control: 'no-store')
    expect(response.headers.fetch(:vary).downcase.split(/,\s*/)).to include('accept', 'accept-language', 'hx-request')

    document = Nokogiri::HTML5(response.body)
    expect(document.at_css('html')['lang']).to eq(language)
    expect(document.at_css('title').text).to eq("#{heading} · Einblick")
    expect(document.css('head style').text).to include('.query-header', '.http-error-page')
    expect(document.css('link[rel="stylesheet"][href^="/assets/"]')).to be_empty
    expect(document.at_css('main h1').text).to eq(heading)
    expect(document.at_css('main code').text).to eq(code.to_s)
    link = document.at_css('main a.btn-primary')
    expect(link['href']).to eq(href)
    expect(link.text).to eq(action)
    expect(document).to show_site_version(response.headers.fetch(:service_version), language)
    navigation = document.css('nav a')
    expect(navigation.map { |link| link['href'] }).to eq(%w[/metrics /logs /traces /events])
    expect(document.css('nav a[aria-current]')).to be_empty
    true
  end
end

RSpec::Matchers.define :show_http_error_fragment do |code, heading, language|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(code)
    expect(response.headers).to include(content_type: 'text/html; charset=utf-8', content_language: language,
                                        cache_control: 'no-store', einblick_view: 'http-error')
    results = Nokogiri::HTML5.fragment(response.body).element_children
    expect(results.map { |node| node['id'] }).to eq(['results'])
    expect(results.first.at_css('[role="alert"] p').text).to eq(heading)
    true
  end
end

BROWSER_TIMEOUT_EMPTY_LABELS = {
  'logs' => 'Sin coincidencias',
  'traces' => 'No hay trazas que coincidan',
  'events' => 'Ningún evento de despliegue coincide con esta búsqueda.'
}.freeze

RSpec::Matchers.define :show_browser_timeout do |path, layout|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(503)
    expect(response.headers[:einblick_query_error]).to eq('timeout')
    expect(response.headers).not_to have_key(:hx_push_url)
    expect(response.headers[:content_language]).to eq('es')
    expect(response.headers[:cache_control]).to eq('no-store')
    signal = URI(path).path.split('/')[1]
    document = Nokogiri::HTML5(response.body)
    results = document.at_css('#results')
    expect(results.css('table, .trace-inspector, .query-alert')).to be_empty
    if layout == 'full'
      alert = document.at_css(".workspace-title > h1##{signal}-heading + #query-timeout[role=alert]:not([hidden])")
      expect(document).to show_timeout_controls(signal, URI(path))
      empty = BROWSER_TIMEOUT_EMPTY_LABELS[signal]
      expect(results.at_css('.empty-state h2')&.text).to eq(empty)
      expect(results).to show_empty_metrics_charts(URI(path)) if signal == 'metrics'
      expect(results.css('figure, a:not([data-clear-instance]):not([data-clear-operation]), button')).to be_empty if empty
    else
      expect(document.at_css('main, form')).to be_nil
      expect(results.css('figure')).to be_empty
      alert = results.at_css('.query-timeout-pill[role=alert]')
    end
    expect(alert&.text).to eq('Tiempo de espera agotado')
    true
  end
end

RSpec::Matchers.define :show_timeout_controls do |signal, uri|
  match(notify_expectation_failures: true) do |document|
    expect(document.at_css("nav a[data-view='#{signal}'][aria-current='page']")).not_to be_nil
    expect(document.at_css('.trace-drawer-timeout h2')&.text).to eq('Tiempo de espera agotado') if %w[logs traces].include?(signal)
    expect(document.css('#activity-panel:not([hidden])')).to be_empty
    expect(document.css('[data-initial-trace], form[id^="metrics-bucket-"]')).to be_empty
    form = document.at_css("form[action='/#{signal}'][method=get]")
    expect(form.at_css('button[data-search-submit]')).not_to be_nil
    selection = URI.decode_www_form(uri.query.to_s).to_h
    expect(document.css('[data-instance-options] a, [data-operation-options] a')).to be_empty
    selection.slice('instance', 'operation').each_key do |name|
      next if selection.key?('trace_id')

      clear = URI(document.at_css("a[data-clear-#{name}]")['href'])
      expect(clear.path).to eq(uri.path)
      fields = %w[service protocol text operation instance min_duration]
      expect(URI.decode_www_form(clear.query).to_h.slice(*fields)).to eq(selection.slice(*fields).except(name))
    end
    selection.slice('text', 'operation', 'trace_id', 'instance', 'min_duration', 'environment').each do |filter, value|
      expect(form.at_css("input[name='#{filter}']")['value']).to eq(value)
    end
    selection.slice('service', 'protocol', 'severity').each do |filter, value|
      expect(form.at_css("select[name='#{filter}'] option[selected]")&.[]('value')).to eq(value)
    end
    expect(form.at_css('button[name=window][aria-pressed=true]')['value']).to eq('15m') if selection['window'] == '15m'
    true
  end
end

RSpec::Matchers.define :limit_custom_dates_to do |cutoff_range|
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5(response.body)
    cutoff = Time.iso8601(document.at_css('#results')['data-retention-start'])
    expect(cutoff_range).to cover(cutoff)
    oldest = cutoff.strftime('%Y-%m-%dT%H:%M:%S')
    expect(document.css('#custom-dates input').map { |date| date['min'] }).to eq([oldest, oldest])
  end
end

RSpec::Matchers.define :preserve_expired_custom_dates do |bounds|
  match(notify_expectation_failures: true) do |response|
    form = Nokogiri::HTML5(response.body).at_css('#trace-filters')
    %w[start end].each do |bound|
      date = form.at_css("#custom-dates:not([hidden]) input[name='#{bound}_utc']:not([disabled])")
      expect(date['value']).to eq(date['min'])
      expect(form.at_css("input[name='#{bound}_time']")['value']).to eq(bounds.fetch("#{bound}_time"))
    end
    true
  end
end

RSpec::Matchers.define :show_complete_search do |view|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    expect(document.at_css("form[action='/#{view}'] button[value='15m'][aria-pressed='true']")).not_to be_nil
    expect(document.css('.workspace-header .query-loading-bar[aria-hidden=true]').length).to eq(1)
    expect(document.at_css('#query-progress[role=status]').text).to be_empty
    results = document.at_css('#results')
    expect(results.css('table, figure, .empty-state')).not_to be_empty
    expect(results['data-initial-query-url']).to be_nil
    if view != 'metrics'
      expect(document.at_css('#activity-content .activity-summary')).not_to be_nil
      expect(document.at_css('#activity-result-total').text).to match(/\d+ match/)
    end
    true
  end
end

RSpec::Matchers.define :show_log_results do |labels|
  match(notify_expectation_failures: true) do |results|
    expect(results.css('thead th').map(&:text)).to include(labels.fetch(:message), labels.fetch(:duration)).and have_attributes(length: 5)
    expect(results.at_css('thead th')['aria-sort']).to eq('descending')
    panel = results.at_css('dialog.details-drawer')
    expect(panel.at_css("##{panel['aria-labelledby']}").text).to eq(labels.fetch(:details))
    close_button = panel.at_css('.details-drawer-header button.close-details-drawer[type=button]')
    expect(close_button['aria-label']).to eq(labels.fetch(:close_details))
    expect(panel.at_css('.details-drawer-content')).not_to be_nil
    true
  end
end

RSpec::Matchers.define :show_full_log_layout do |language, labels, status|
  match(notify_expectation_failures: true) do |document|
    expect(document.at_css('html')['lang']).to eq(language)
    expect(document.at_css('title').text).to eq(labels.fetch(:title))
    expect(document.at_css('h1').text).to eq(labels.fetch(:heading))
    expect(document.at_css('link[href^="/assets/site.css"]')['href']).to match(%r{\A/assets/site\.css\?v=[0-9a-f]{64}\z})
    expect(document.at_css('script[src^="/assets/site.js"]')['src']).to match(%r{\A/assets/site\.js\?v=[0-9a-f]{64}\z})
    if status == 200
      expect(document.at_css('label[for=service]').text).to eq(labels.fetch(:service))
      actions = document.at_css('.filters > .actions')
      expect(actions.at_css('a.btn-outline[href="/logs"]').text).to eq(labels.fetch(:reset))
      expect(actions.at_css('a + button.btn-primary[type=submit]').text).to eq(labels.fetch(:submit))
      expect(document.at_css('#query-progress[role=status]')['data-message']).to eq(labels.fetch(:searching))
      expect(document).to show_log_activity_controls(labels)
      expect(document.at_css('label[for=text]').text).to eq(labels.fetch(:message))
      expect(document.css('#text, #trace-id').map { |input| input['placeholder'] }).to eq(labels.values_at(:message_hint, :trace_id_hint))
      expect(document.at_css('.filters > #time-range-label').text).to eq(labels.fetch(:time_range))
      expect(document.at_css('#custom-range').text).to eq(labels.fetch(:custom))
      expect(document.at_css('label[for=refresh-interval]').text).to eq(labels.fetch(:auto_refresh))
      intervals = document.css('#refresh-interval option')
      expect(intervals.map(&:text)).to eq([labels.fetch(:refresh_off), '15s', '30s', '60s'])
      expect(intervals.map { |option| option['value'] }).to eq(%w[off 15s 30s 60s])
      expect(document.at_css('#query-failure[hidden]')).to show_log_failure_status(labels.fetch(:retry))
    end
    true
  end
end

RSpec::Matchers.define :show_log_failure_status do |retry_label|
  match(notify_expectation_failures: true) do |failure|
    expect(failure.at_css('#retry-query[type=button]').text).to eq(retry_label)
    expect(failure.at_css('#open-logs[href="/logs"][hidden]').text).not_to be_empty
    expect(failure.at_css('#query-failure-message').text).to be_empty
    true
  end
end

RSpec::Matchers.define :show_log_activity_controls do |labels|
  match(notify_expectation_failures: true) do |document|
    activity = document.at_css('#activity-panel')
    expect(activity.key?('hidden')).to be(false)
    expect(activity.at_css('#activity-heading').text.strip).to eq(labels.fetch(:activity))
    chart = activity.at_css('#activity-content .activity-summary')
    expect(chart.css('a.activity-bar[href]')).not_to be_empty
    expect(activity.at_css('#activity-result-total').text).to eq(chart['data-total-label'])
    expect(activity.at_css('#activity-interval').text).to eq(chart['data-interval-label'])
    true
  end
end

RSpec::Matchers.define :serve_fingerprinted_site_assets do
  match(notify_expectation_failures: true) do |assets|
    expect(assets.size).to eq(2)
    assets.each do |url, response|
      uri = URI.parse(url)
      expect(response.code).to eq(200), "expected #{uri.path} to be served successfully"
      version = URI.decode_www_form(uri.query).to_h.fetch('v')
      expect(version).to eq(Digest::SHA256.hexdigest(response.body)), "expected #{uri.path} to identify its served content"
    end
  end
end

RSpec::Matchers.define :serve_png_icon do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(response.headers[:content_type]).to eq('image/png')
    expect(response.body.bytes.first(8)).to eq([137, 80, 78, 71, 13, 10, 26, 10])
  end
end

RSpec::Matchers.define :show_selected_logs do |service, records, receipt_windows|
  match(notify_expectation_failures: true) do |response|
    rows = LogView.rows(response)
    expect(rows.size).to eq(records.size)
    rows.zip(records).each do |row, record|
      expect(row).to show_log_entry(service, record, receipt_windows.fetch(record))
    end
  end
end

RSpec::Matchers.define :show_log_entry do |service, record, receipt_window|
  match(notify_expectation_failures: true) do |row|
    labels = LogView::LABELS.fetch(row.ancestors('#results').first['lang'])
    panel = LogView.inspector(row)
    message = record.body&.string_value
    if record.body && record.body.value != :string_value
      message = labels.fetch(:structured)
      expect(panel.at_css('.detail-body-value code').text).to eq(record.body.int_value.to_s)
    end
    message = labels.fetch(:no_message) if message.to_s.strip.empty?
    expect(row.at_css('summary').text.strip).to eq(message)
    expect(panel.at_css('.detail-body').text).to eq(message)
    expect(row.at_css('.service').text).to eq(service)
    expect(LogView.timestamp(row.at_css('time'))).to eq(record.time_unix_nano)
    timing = panel.at_css('.details-timing')
    expect(timing.at_css('summary').text).to eq(labels.fetch(:timing))
    timestamps = [record.time_unix_nano, record.observed_time_unix_nano].select(&:positive?)
    expect(timing).to show_exact_log_timestamps(timestamps, receipt_window)
    trace = record.trace_id.unpack1('H*')
    span = record.span_id.unpack1('H*')
    expect(timing.css('.detail-id').map(&:text)).to eq([trace, span].reject(&:empty?))
    expect(timing.css('.related-logs').map(&:text)).to eq(trace.size == 32 ? [labels.fetch(:related_logs)] : [])
  end
end

RSpec::Matchers.define :show_exact_log_timestamps do |original_timestamps, receipt_window|
  match(notify_expectation_failures: true) do |timing|
    times = timing.css('time')
    expect(times.map(&:text)).to eq(times.map { |time| time['datetime'] })
    timestamps = times.map { |time| LogView.timestamp(time) }
    expect(timestamps[0...-1]).to eq(original_timestamps)
    expect(receipt_window).to cover(timestamps.last)
  end
end

RSpec::Matchers.define :show_log_time_fallbacks do |records, receipt_windows|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    rows = LogView.rows(response)
    expect(rows.size).to eq(records.size)
    rows.zip(records).each do |row, record|
      expect(row).to show_log_time_fallback(record, receipt_windows.fetch(record))
    end
  end
end

RSpec::Matchers.define :show_log_time_fallback do |record, receipt_window|
  match(notify_expectation_failures: true) do |row|
    panel = LogView.inspector(row)
    expect(panel.at_css('.detail-body').text).to eq(record.body.string_value)
    timing_panel = panel.at_css('.details-timing')
    observed = record.observed_time_unix_nano
    expect(timing_panel).to show_exact_log_timestamps([observed].select(&:positive?), receipt_window)
    timing = LogView.fields(timing_panel).filter_map do |label, value|
      time = value.at_css('time')
      [label, LogView.timestamp(time)] if time
    end.to_h
    receipt = timing.fetch('Received')
    summary = panel.at_css('.detail-timestamps')
    if observed.positive?
      expect(timing).to eq('Observed time' => observed, 'Received' => receipt)
      expect(summary.css('dt').map(&:text)).to eq(['Observed time', 'Received'])
      expect(summary.css('dd').last.text).to show_receipt_offset((receipt - observed).fdiv(1_000_000_000), 'later')
    else
      expect(timing).to eq('Received' => receipt)
      expect(summary.css('dt').map(&:text)).to eq(['Received'])
    end
    selected_time = timing.fetch(summary.at_css('dt').text)
    expect(summary.at_css('time').text).to end_with(' UTC')
    expect(LogView.timestamp(summary.at_css('time'))).to eq(selected_time)
    expect(LogView.timestamp(row.at_css('time'))).to eq(selected_time)
  end
end

RSpec::Matchers.define :exhaust_log_search do
  match(notify_expectation_failures: true) do |response|
    expect(Nokogiri::HTML5.fragment(response.body).at_css('a.next')).to be_nil
  end
end

RSpec::Matchers.define :show_related_log_search do |filters|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    page = Nokogiri::HTML5(response.body)
    expect(page.at_css('#trace-id')['value']).to eq(filters.fetch('trace_id'))
    expect(response).to preserve_log_filters(filters, 'full')
  end
end

RSpec::Matchers.define :show_log_messages do |*messages|
  match do |response|
    @actual = LogView.rows(response).map { |row| row.at_css('summary').text.strip }
    @actual == messages
  end

  failure_message do
    "expected only log messages #{messages.inspect}, got #{@actual.inspect}"
  end
end

RSpec::Matchers.define :show_log_severity do |severity|
  match(notify_expectation_failures: true) do |response|
    expect(LogView.rows(response).map { |row| row.at_css('.severity').text.split.join(' ') }).to eq([severity])
  end
end

RSpec::Matchers.define :preserve_log_filters do |filters, layout = 'partial'|
  match(notify_expectation_failures: true) do |response|
    path = LogView.query_url(response, layout)
    expect(path.path).to eq('/logs')
    expect(URI.decode_www_form(path.query).to_h).to eq(filters)
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    expect(results['data-start-time']).to eq(filters.fetch('start_time'))
    expect(results['data-end-time']).to eq(filters.fetch('end_time'))
  end
end

RSpec::Matchers.define :show_literal_log do |service, message, term|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5.fragment(response.body)
    expect(document.css('#results script, #results img, #results b')).to be_empty
    row = document.at_css('tbody .log-row')
    expect(row.at_css('summary')).to show_message_match(term)
    expect(row.at_css('.service').text).to eq(service)
    expect(row.at_css('.severity').text).to include('100')
    panel = LogView.inspector(row)
    expect(panel.css('pre')).to be_empty
    expect(panel.at_css('.detail-body').text).to eq(message)
    expect(panel).to show_http_log_summary
    attributes = LogView.fields(panel.at_css('.detail-attributes'))
    expect(attributes.fetch('request.id').text).to eq('<img src=x>attribute')
    expect(attributes.fetch('large_integer').text).to eq('9007199254740993')
    expect(LogView.fields(attributes.fetch('request.context')).fetch('request.id').text).to eq('ede10ddb-ae2e-4dd7-9146-dc585768aa9d')
    nested = attributes.fetch('nested')
    expect(nested.css('details > summary').map(&:text)).to eq(['Key-value pairs (1)', 'List (3)'])
    expect(nested.css('ol .detail-value-text').map(&:text)).to eq(['true', '1.25', 'AP8='])
    source = panel.at_css('.detail-source')
    expect(source.at_css('dt[aria-description="service.name"] + dd').text).to eq(service)
    expect(source.at_css('dt[aria-description="service.version"] + dd').text).to eq('0.0.0')
    expect(LogView.fields(source).fetch('Schema URL').text).to eq('https://opentelemetry.io/schemas/1.43.0')
    expect(source.at_css('.scope-fields dd').text).to eq('e01-client')
  end
end

RSpec::Matchers.define :show_message_match do |term|
  match(notify_expectation_failures: true) do |summary|
    expect(summary.css('mark').map(&:text)).to eq([term])
    expect(summary.text.strip).to start_with('…ɸ').and end_with('é…')
  end
end

RSpec::Matchers.define :show_empty_message_search do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    expect(response).to show_log_outcome('empty', 'en')
    document = Nokogiri::HTML5(response.body)
    expect(document.css('#results .empty-state img')).to be_empty
    expect(document.at_css('#clear-message:not([hidden])')['aria-label']).to eq('Clear search')
  end
end

RSpec::Matchers.define :show_http_log_summary do
  match(notify_expectation_failures: true) do |panel|
    expect(panel.at_css('.result-environment').text).to eq('development')
    summary = panel.css('.detail-summary-fields > div').to_h { |field| [field.at_css('dt').text, field.at_css('dd').text] }
    expect(panel).to show_request_summary('HTTP status', '200', '235.06 ms')
    event, received = panel.css('.details-timing time').to_a.values_at(0, -1).map { |time| LogView.timestamp(time) }
    direction = received > event ? 'later' : 'earlier'
    expect(summary.fetch('Received')).to show_receipt_offset((received - event).abs / 1_000_000_000, direction)
  end
end

RSpec::Matchers.define :show_log_request do |label, status, duration|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    rows = LogView.rows(response)
    expect(rows.size).to eq(1)
    expect(rows.first.at_css('.duration-column').text).to eq(duration)
    expect(LogView.inspector(rows.first)).to show_request_summary(label, status, duration)
  end
end

RSpec::Matchers.define :show_request_summary do |label, status, duration|
  match(notify_expectation_failures: true) do |panel|
    fields = panel.css('.detail-highlight-fields > div').to_h { |field| [field.at_css('dt').text, field.at_css('dd').text] }
    expect(fields).to eq(label => status, 'Request duration' => duration)
  end
end

RSpec::Matchers.define :show_receipt_offset do |seconds, direction|
  match(notify_expectation_failures: true) do |offset|
    if seconds < 0.001
      expect(offset).to eq("<1 ms #{direction}")
    else
      amount, unit, shown_direction = offset.split
      unit_seconds = { 'ms' => 0.001, 's' => 1, 'min' => 60, 'h' => 3600, 'd' => 86_400 }.fetch(unit)
      expect(shown_direction).to eq(direction)
      expect(amount.to_i * unit_seconds).to be_within(unit_seconds / 2.0).of(seconds)
    end
  end
end

RSpec::Matchers.define :show_blank_log_details do |label, messages|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    rows = LogView.rows(response)
    expect(rows.map { |row| row.at_css('details > summary').text.strip }).to eq([label] * messages.size)
    expect(rows.map { |row| LogView.inspector(row).at_css('.detail-body-value code').text }).to eq(messages)
    expect(rows.map { |row| LogView.inspector(row).at_css('.detail-body-value .detail-value-label').text }).to all(eq('Leere Zeichenfolge'))
  end
end

RSpec::Matchers.define :show_log_pages do |service, records, receipt_windows, sizes|
  match(notify_expectation_failures: true) do |responses|
    expect(responses.map(&:code)).to eq([200] * sizes.size)
    rows = responses.map { |response| LogView.rows(response) }
    expect(rows.map(&:size)).to eq(sizes)
    rows.flatten.zip(records).each do |row, record|
      expect(row).to show_log_entry(service, record, receipt_windows.fetch(record))
    end
    expect(responses.last).to exhaust_log_search
  end
end

RSpec::Matchers.define :continue_full_page_log_search do |first_message, next_message|
  match(notify_expectation_failures: true) do |responses|
    first, next_page = responses
    expect(first).to show_log_view('full', 'en', 200).and show_log_messages(first_message)
    expect(next_page).to show_log_view('full', 'en', 200).and show_log_messages(next_message).and exhaust_log_search
    expect(LogView.query_url(next_page, 'full')).to eq(LogView.query_url(first, 'full'))
    expect(next_page).to keep_log_time_bounds(first)
    counts = responses.map { |response| Nokogiri::HTML5(response.body).at_css('#activity-result-total').text }
    expect(counts).to eq(['2 matches', '2 matches'])
  end
end

RSpec::Matchers.define :show_log_outcome do |outcome, language|
  match(notify_expectation_failures: true) do |response|
    labels = LogView::LABELS.fetch(language)
    document = Nokogiri::HTML5.fragment(response.body)
    results = document.at_css('#results')
    expect(results.css('table')).to be_empty
    expect(results.css('.log-row time')).to be_empty
    if outcome == 'empty'
      empty = results.at_css('.empty-state')
      expect(empty.at_css('h2').text).to eq(labels.fetch(:empty))
      expect(empty.css('a[href], button')).to be_empty
    else
      expect(results).to show_log_alert(outcome, labels, document.at_css('main'))
    end
    expect(results.text).not_to match(/query error|catalog error|unavailable_logs|select l\.id/i)
  end
end

RSpec::Matchers.define :show_log_alert do |outcome, labels, full|
  match(notify_expectation_failures: true) do |results|
    alert = results.at_css('[role=alert]')
    expect(alert.at_css('p').text).to start_with(labels.fetch(outcome.to_sym))
    if full || outcome == 'broken link'
      expect(results.at_css('a[href="/logs"]').text).to eq(labels.fetch(:open_logs))
    else
      expect(results.css('a')).to be_empty
    end
    true
  end
end

RSpec::Matchers.define :show_time_and_severity_controls do
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5(response.body)
    presets = document.at_css('.filters > .time-presets[aria-labelledby=time-range-label]')
    expect(presets.css('button').map(&:text)).to eq(%w[15m 1h 3h 6h 12h 24h 3d 7d Custom])
    expect(presets.css('button[aria-pressed=true]').map(&:text)).to eq(['1h'])
    expect(document.css('#custom-dates[hidden] input[type=datetime-local][disabled]').length).to eq(2)
    expect(document.css('#log-filters .actions button[type=submit]').map(&:text)).to eq(['Search'])
    expect(document.at_css('#activity-panel .activity-header [role=status] #activity-result-total').text).to match(/\d+ match/)
    expect(document.at_css('.workspace-title > #partial-range[hidden]')).not_to be_nil
    expect(document.css('#severity option').map(&:text)).to eq(['All severities', 'Debug', 'Info', 'Warn', 'Error', 'Fatal'])
  end
end

RSpec::Matchers.define :show_only_selected_preset do |preset|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    buttons = Nokogiri::HTML5(response.body).css('.time-presets button[name=window]')
    expect(buttons.map { |button| [button.text, button['aria-pressed']] }).to eq([[preset, 'true']])
  end
end

RSpec::Matchers.define :preserve_recent_window do |preset, seconds, expected_end, filters = {}, layout = 'partial'|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    url = LogView.query_url(response, layout)
    expect(url.path).to eq('/logs')
    query = URI.decode_www_form(url.query).to_h
    window = preset.downcase
    expect(query).to eq(filters.merge('window' => window))
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    ending = Time.iso8601(results['data-end-time'])
    beginning = Time.iso8601(results['data-start-time'])
    expect(ending.to_r - beginning.to_r).to eq(seconds)
    expect(expected_end).to cover(ending)
    expect(results['data-window']).to eq(window)
  end
end

RSpec::Matchers.define :keep_log_time_bounds do |before|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    original = Nokogiri::HTML5(before.body).at_css('#results')
    actual = Nokogiri::HTML5(response.body).at_css('#results')
    expect(actual['data-start-time']).to eq(original['data-start-time'])
    expect(actual['data-end-time']).to eq(original['data-end-time'])
  end
end

RSpec::Matchers.define :offer_log_search_window do |window|
  match(notify_expectation_failures: true) do |response|
    query = URI.decode_www_form(LogView.query_url(response, 'full').query).to_h
    expect(query['window']).to eq(window)
    doc = Nokogiri::HTML5(response.body)
    expect(doc.css('#log-filters [data-search-submit]').map { |button| button['value'] }).to eq([window, window])
    true
  end
end

RSpec::Matchers.define :show_custom_log_range do |bounds|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    doc = Nokogiri::HTML5(response.body)
    expect(doc.at_css('#custom-range')['aria-expanded']).to eq('true')
    dates = doc.at_css('#custom-dates:not([hidden])')
    expect(dates.css('input[required]:not([disabled])').map { |date| date['aria-label'] }).to eq(['From (UTC)', 'To (UTC)'])
    expect(dates.css('label')).to be_empty
    results = doc.at_css('#results')
    cutoff = Time.iso8601(results['data-retention-start'])
    oldest = cutoff.strftime('%Y-%m-%dT%H:%M:%S')
    expect(dates.css('input').map { |date| date['min'] }).to eq([oldest, oldest])
    visible_start = [cutoff, Time.iso8601(bounds.fetch('start_time'))].max
    expect(dates.at_css('#start-utc')['value']).to eq(visible_start.strftime('%Y-%m-%dT%H:%M:%S'))
    expect(results['data-start-time']).to eq(bounds.fetch('start_time'))
    expect(results['data-end-time']).to eq(bounds.fetch('end_time'))
    url = LogView.query_url(response, 'full')
    params = URI.decode_www_form(url.query).to_h
    expect(params).to include(bounds)
    expect(params.keys).not_to include('window', 'search_window', 'custom')
    true
  end
end

RSpec::Matchers.define :show_activity_error do |status, outcome|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(status)
    expect(response.headers).to include(einblick_view: 'logs-activity', cache_control: 'no-store')
    expect(response).to show_log_outcome(outcome, 'en')
    true
  end
end

RSpec::Matchers.define :show_localized_log_activity do |language|
  match(notify_expectation_failures: true) do |response|
    labels = LogView::LABELS.fetch(language)
    expect(response.code).to eq(200)
    expect(response.headers).to include(content_type: 'text/html; charset=utf-8', content_language: language,
                                        cache_control: 'no-store', einblick_view: 'logs-activity')
    expect(response.headers[:vary].split(',').map { |value| value.strip.downcase }).to include('accept-language')
    doc = Nokogiri::HTML5.fragment(response.body)
    summary = doc.at_css('.activity-summary')
    expect(summary['lang']).to eq(language)
    expect(summary['data-interval-label']).to eq(labels.fetch(:activity_interval))
    expect(summary['data-interval-detail']).to eq(labels.fetch(:activity_interval_detail))
    expect(doc.at_css('.activity-tooltip')['data-search']).to eq(labels.fetch(:submit))
    bars = doc.css('[role=group] a.activity-bar[href]')
    expect(bars).not_to be_empty
    bars.each do |bar|
      target = URI(bar['href'])
      bounds = URI.decode_www_form(target.query).to_h
      expect(target.path).to eq('/logs')
      expect(bounds.values_at('start_time', 'end_time')).to eq([bar['data-start'], bar['data-end']])
    end
    expect(bars.map { |bar| bar['aria-label'] }).to all(include('UTC'))
    expect(bars.first.ancestors.none? { |parent| parent['aria-hidden'] == 'true' }).to be(true)
    true
  end
end

RSpec::Matchers.define :show_activity_counts do |counts, page|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    doc = Nokogiri::HTML5.fragment(response.body)
    total_label = counts.sum == 1 ? '1 match' : "#{counts.sum} matches"
    summary = doc.at_css('.activity-summary')
    expect(summary['data-total-label']).to eq(total_label)
    expect(summary.text).not_to include(total_label)
    bars = doc.css('.activity-bar')
    expect(bars.map { |bar| bar['data-count'].to_i }).to eq(counts)
    results = Nokogiri::HTML5(page.body).at_css('#results')
    expect(bars.first['data-start']).to eq(results['data-start-time'])
    expect(bars.last['data-end']).to eq(results['data-end-time'])
    expect(bars.each_cons(2).map { |left, right| left['data-end'] == right['data-start'] }).to all(be(true))
    true
  end
end

RSpec::Matchers.define :show_activity_for_retained_rows do
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    cutoff = results['data-retention-start']
    expect(Time.iso8601(cutoff)).to be > Time.iso8601(results['data-start-time'])
    expect(results.key?('data-partial-range')).to be(true)
    summary = results.at_css('template .activity-summary')
    expect(summary['data-total-label']).to eq('1 match')
    bars = summary.css('.activity-bar')
    expect(bars.sum { |bar| bar['data-count'].to_i }).to eq(1)
    expect(bars.first['data-start']).to eq(cutoff)
    expect(bars.last['data-end']).to eq(results['data-end-time'])
    true
  end
end

RSpec::Matchers.define :show_partial_range_in_title do |view|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5(response.body)
    expect(document.at_css('.workspace-title > #query-timeout[role=alert][hidden]')).not_to be_nil
    badges = document.css('.workspace-title > h1:not([hidden]) ~ :not([hidden])')
    expected = view == 'Traces' ? %w[trace-sampling partial-range] : ['partial-range']
    expect(badges.map { |badge| badge['id'] }).to start_with(*expected)
    notice = document.at_css("#partial-range[role=status][tabindex='0']")
    expect(notice.text).to eq('Partial range')
    expect(notice['aria-description']).to eq('Older data is outside local retention.')
    expect(document.css('#partial-range').length).to eq(1)
  end
end

RSpec::Matchers.define :report_partial_range do |expected|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    results = Nokogiri::HTML5.fragment(response.body).at_css('#results')
    expect(results.key?('data-partial-range')).to eq(expected)
  end
end

RSpec::Matchers.define :show_clipped_activity_labels do |start_time, end_time|
  match(notify_expectation_failures: true) do |response|
    expect(response.code).to eq(200)
    document = Nokogiri::HTML5.fragment(response.body)
    first, *_, last = document.css('.activity-bar')
    expect(document.at_css('.activity-summary')['data-interval-label']).to eq('1min buckets')
    expect(first['aria-label']).to include('10:30 – 10:31 UTC')
    expect(last['aria-label']).to include('11:00 – 11:01 UTC')
    date = Time.iso8601(start_time).to_date
    expect([first['data-tooltip-start'], first['data-tooltip-end']]).to eq(["#{date}T10:30:00Z", "#{date}T10:31:00Z"])
    expect([last['data-tooltip-start'], last['data-tooltip-end']]).to eq(["#{date}T11:00:00Z", "#{date}T11:01:00Z"])
    expect(first['data-start']).to eq(start_time)
    expect(last['data-end']).to eq(end_time)
    expect(document.css('.activity-summary details')).to be_empty
    last_tick = document.css('.activity-axis time').last
    expect(last_tick.text).to end_with('11:00 UTC')
    expect(last_tick['tabindex']).to eq('0')
    true
  end
end

RSpec::Matchers.define :show_activity_times_for do |event_time|
  match(notify_expectation_failures: true) do |response|
    document = Nokogiri::HTML5.fragment(response.body)
    expect(document.at_css('.activity-summary')['data-interval-label']).to eq('1s buckets')
    start = Time.iso8601(event_time).floor
    bucket = document.at_css(%(.activity-bar[data-start="#{start.iso8601}"]))
    expect(bucket['data-start']).to eq(start.iso8601)
    expect(bucket['data-end']).to eq((start + 1).iso8601)
    expect(bucket['aria-label']).to include(start.strftime('%H:%M:%S'), (start + 1).strftime('%H:%M:%S'))
    ticks = document.css('.activity-axis time')
    expect(ticks.map { |tick| tick['datetime'] }).to include(start.iso8601)
    tooltip = document.at_css('.activity-tooltip.site-tooltip[hidden][data-search="Search"]')
    expect(tooltip['data-count-label']).to eq('Logs')
    expect(tooltip.text.strip).to be_empty
    expect(ticks.map(&:text).grep(/UTC/)).to eq([ticks.last.text])
    true
  end
end
