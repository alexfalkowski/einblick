# frozen_string_literal: true

Given('acknowledged logs for a configured service') do
  prepare_catalogued_logs
end

Given('acknowledged recent logs for a configured service with matching requests and other messages, severities and traces') do
  prepare_recent_catalogued_logs
end

Given('an acknowledged log with markup-like content') do
  prepare_markup_log
end

Given('acknowledged logs with blank messages') do
  prepare_blank_logs
end

Given('acknowledged logs beyond the signed nanosecond range') do
  prepare_unsigned_logs
end

Given('acknowledged logs on both sides of the local retention cutoff') do
  prepare_activity_retention_logs
end

Given('an acknowledged {string} request log with status {string} and duration {string}') do |protocol, status, duration|
  prepare_request_log(protocol, status, duration)
end

Given('acknowledged logs with related requests of different severities and messages') do
  prepare_related_log_search
end

Given('acknowledged logs without an event time, one with an observation time') do
  prepare_logs_without_event_time
end

Given('acknowledged recent logs with matching requests and other messages, severities and traces') do
  prepare_recent_filtered_logs
end

Given('acknowledged matching logs immediately before and on a bucket boundary') do
  prepare_activity_boundary_logs
end

When('I open the Einblick home page') do
  @home = site_client.open('/', 'en', max_redirects: 0)
end

When('I open a mistyped page address') do
  @mistyped_page = site_client.open('/logz', 'en', max_redirects: 0)
end

When('I open a mistyped page address with browser languages {string}') do |preferences|
  @mistyped_page = site_client.open('/logz', preferences, max_redirects: 0)
end

When('I submit an in-page search to a mistyped page address') do
  @mistyped_page = site_client.submit('/logz', {}, 'en')
end

When('a client requests a mistyped page address as protobuf JSON') do
  @mistyped_page = site_client.open('/logz', 'en', headers: { accept: 'application/pbjson' }, max_redirects: 0)
end

When('I open the log query API address in a German browser') do
  @response = site_client.open('/einblick.v1.Service/ListLogs', 'de')
end

When('I reach the HTTP request limit while searching Logs') do
  reach_http_request_limit
end

When('I open the Logs page and load its assets') do
  open_logs_with_assets
end

When('I choose the {string} time range') do |preset|
  choose_time_range(preset)
end

When('I choose {string} with a {int}-minute query limit') do |preset, minutes|
  choose_configured_time_range(preset, minutes)
end

When('I submit the displayed search filters') do
  submit_displayed_search
end

When('I reopen a custom time range, press Search, and continue to the next page') do
  submit_and_reopen_custom_search
end

When('I reopen a saved Custom range that overlaps retention and press Search without JavaScript') do
  resubmit_overlapping_custom_range
end

When('I open and resubmit a range that overlaps local retention on {string}') do |view|
  search_across_retention(view)
end

When('I request activity with invalid time bounds') do
  load_activity_outside_a_valid_search
end

When('I request log and trace activity with normal and expired query budgets') do
  request_activity_with_query_budgets
end

When('I load activity for a range with clipped minute buckets') do
  load_activity_for_clipped_range
end

When('I view activity for a message search displayed one log at a time') do
  load_activity_for_filtered_page
end

When('I edit the dates for a {string} search and clear its message filter') do |range|
  clear_message_with_edited_dates(range)
end

When('I repeat a search for the {string} range after a new log arrives in the {string} view') do |range, layout|
  repeat_search_after_log_arrives(range, layout)
end

When('I reload the {string} search link after a new log arrives') do |range|
  repeat_search_after_log_arrives(range, 'full', reload: true)
end

When('I clear the message filter before rerunning a one-hour search after a new log arrives') do
  clear_message_then_refresh
end

When('I open a saved search from {string} to {string}') do |start_time, end_time|
  open_saved_search(start_time, end_time)
end

When('I submit Custom picker dates {string} and {string}') do |start_utc, end_utc|
  submit_picker_dates(start_utc, end_utc)
end

When('I open a Logs link with UTC picker fields alone') do
  open_picker_only_bookmark
end

When('I investigate them in a {string} view with browser languages {string}') do |layout, languages|
  investigate_logs(layout, languages)
end

When('I load activity for that search with browser languages {string}') do |languages|
  load_log_activity(languages)
end

When('I investigate it in the Logs page') do
  investigate_logs('full', 'en')
end

When(/^I submit the browser filters (\{.*\})$/) do |filters|
  submit_browser_filters(filters)
end

When('I search for the literal markup in that message') do
  investigate_logs('partial', 'en', 'text' => Einblick::Site::MARKUP_TERM)
end

When('I clear a message search with no matches in the {string} view') do |layout|
  clear_message_search(layout)
end

When('I read the selected logs in two-record pages') do
  read_log_pages
end

When('I choose the last 15 minutes and follow Next page without htmx') do
  search_and_page_without_htmx
end

When('I reload the paged search link after a matching log arrives') do
  refresh_paged_search
end

When('I find related logs from a later page of an active message and severity search') do
  find_related_logs
end

When('I find related logs from a 15-minute search') do
  find_recent_related_logs
end

When('I investigate with {string} in a {string} view with browser languages {string}') do |outcome, layout, languages|
  investigate_log_outcome(outcome, layout, languages)
end

When('I submit a query while local log storage is unavailable and try again after recovery') do
  submit_logs_with_storage_unavailable
end

When('the HTTP deadline expires during my Spanish log search in the {string} view') do |layout|
  submit_logs_at_http_deadline(layout)
end

When('the query deadline expires while I request these views in Spanish with {int} hours of retention') do |hours, views|
  request_views_with_expired_query_budget(views.hashes, hours)
end

When('I open these malformed saved searches') do |searches|
  @malformed_searches = open_saved_searches(searches.hashes)
end

When('I open these saved searches during a query timeout and submit their forms after recovery') do |searches|
  retry_saved_searches(searches.hashes)
end

When('I open the initial {word} search for the last 15 minutes') do |view|
  @response = site_client.open("/#{view.downcase}?window=15m", 'en')
end

When('I retry the Spanish log search without JavaScript after the query deadline expires') do
  submit_logs_with_expired_budget
  retry_timed_out_logs
end

When('I retry the Spanish log search without JavaScript after the HTTP deadline expires') do
  submit_logs_at_http_deadline('full')
  retry_timed_out_logs
end

When('I retry the search after a broken log link times out waiting for a query slot') do
  open_broken_log_link_at_http_deadline
  retry_timed_out_logs
end

Then('I should be redirected to Logs') do
  expect(@home.code).to eq(302)
  expect(@home.headers[:location]).to eq('/logs')
end

Then('the mistyped page should return 404') do
  expect(@mistyped_page.code).to eq(404)
end

Then('the missing page should show {string} in {string} with a link labelled {string} to Logs') do |heading, language, action|
  expect(@mistyped_page).to show_http_error_page(404, heading, language, action, '/logs')
end

Then('the missing search should offer to open Logs in a 404 fragment') do
  expect(@mistyped_page).to show_http_error_fragment(404, 'Page not found', 'en')
  expect(Nokogiri::HTML5.fragment(@mistyped_page.body).at_css('a[href="/logs"]').text).to eq('Open Logs')
end

Then('the mistyped page should return the standard 404 error') do
  expect(@mistyped_page.code).to eq(404)
  expect(@mistyped_page.headers[:content_type]).to eq('text/error; charset=utf-8')
  expect(@mistyped_page.body.strip).to eq('http: not found')
end

Then('I should see a German method error with a link to Logs and POST allowed') do
  expect(@response).to show_http_error_page(405, 'Methode nicht erlaubt', 'de', 'Protokolle öffnen', '/logs')
  expect(@response.headers.fetch(:allow)).to eq('POST')
end

Then('the rate-limited page should show when to retry the same search') do
  expect(@limited_page).to show_http_error_page(429, 'Too many requests', 'en', 'Try again', '')
  delay = @limited_page.headers.fetch(:retry_after)
  expect(delay.to_i).to be_positive
  expect(@limited_page.headers.fetch(:ratelimit)).to include('r=0')
  expect(@limited_page.headers.fetch(:ratelimit_policy)).not_to be_empty
  expect(Nokogiri::HTML5(@limited_page.body).at_css('main p').text).to include("Try again in #{delay} s.")
end

Then('an in-page search should return a localized rate limit alert') do
  expect(@limited_search).to show_http_error_fragment(429, 'Demasiadas solicitudes', 'es')
  expect(@limited_search.headers.fetch(:retry_after).to_i).to be_positive
  expect(Nokogiri::HTML5.fragment(@limited_search.body).at_css('a[href="/logs"]')).to be_nil
end

Then('a client requesting protobuf JSON should receive the standard rate limit error') do
  expect(@limited_client.code).to eq(429)
  expect(@limited_client.headers.fetch(:content_type)).to eq('text/error; charset=utf-8')
  expect(@limited_client.headers.fetch(:retry_after).to_i).to be_positive
  expect(@limited_client.body.strip).to eq('Too Many Requests')
end

Then('I should see the time presets and five severity choices on the Logs page') do
  expect(@response).to show_log_view('full', 'en', 200)
  expect(@response).to show_time_and_severity_controls
end

Then('the page should serve versioned assets and the Einblick tab icon') do
  expect(@site_assets).to serve_fingerprinted_site_assets
  expect(@favicon).to serve_png_icon
end

Then('the query link should preserve the {string} window of {int} minutes ending now for the selected service') do |preset, minutes|
  expect(@response).to preserve_recent_window(preset, minutes * 60, @preset_started..@preset_finished, @query.slice('service'))
end

Then('{string} should be the only available preset and should search the last {int} minutes') do |preset, minutes|
  expect(@preset_page).to show_only_selected_preset(preset)
  expect(@response).to preserve_recent_window(preset, minutes * 60, @preset_started..@preset_finished)
end

Then('the results should retain the original fractional seconds') do
  expect(@response).to preserve_log_filters(@query)
end

Then('the exact custom time range and matching logs should survive resubmission and paging') do
  expect(@custom_reload).to show_custom_log_range(@custom_bounds)
  expect(@custom_resubmitted).to show_custom_log_range(@custom_bounds)
  expect(@custom_next).to show_custom_log_range(@custom_bounds)
  expect(@custom_resubmitted).to show_selected_logs(@query_service, @expected_query_records.take(2), @query_receipt_windows)
  expect(@custom_next).to show_selected_logs(@query_service, @expected_query_records[2, 2], @query_receipt_windows)
end

Then('the native search should keep both exact saved bounds') do
  expect(@response).to show_custom_log_range(@custom_bounds)
end

Then('{string} should show Partial range beside its title and clear it for a recent search') do |view|
  expect(@retention_page).to show_partial_range_in_title(view)
  expect(@retention_search).to report_partial_range(true)
  expect(@recent_search).to report_partial_range(false)
end

Then('I should see only the retained log') do
  expect(@response).to show_log_messages(@retained_record.body.string_value)
end

Then('the chart should count that log over the retained range of the results') do
  expect(@response).to show_activity_for_retained_rows
end

Then('the chart should count both matching logs in adjacent labelled buckets') do
  expect(@response).to show_log_messages('on the bucket boundary')
  expect(@log_activity).to show_activity_counts([0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0], @response)
  expect(@log_activity).to show_activity_times_for(@query.fetch('start_time'))
end

Then('each activity query should log its duration and outcome') do
  @completed_activity.each do |signal, response|
    timed_out = @timed_out_activity.fetch(signal)
    expect(response.code).to eq(200), "#{signal} activity should succeed within budget"
    expect(timed_out).to show_browser_timeout("/#{signal}s/activity", 'partial')

    fields = { 'component' => "#{signal}s", 'duration' => match(/\A\d.*s\z/) }
    completed = fields.merge(
      'request_id' => response.headers.fetch(:request_id), 'system' => 'http', 'code' => 200,
      'query_duration' => match(/\A\d.*s\z/)
    )
    failed = fields.merge(
      'request_id' => timed_out.headers.fetch(:request_id), 'msg' => "#{signal} activity query failed",
      'error' => 'context deadline exceeded'
    )
    expect(@activity_diagnostics).to include(a_hash_including(completed), a_hash_including(failed))
  end
end

Then('the minute bucket tooltips should show enclosing minutes and their searches should keep the exact endpoints') do
  expect(@log_activity).to show_clipped_activity_labels(query_fixture_date('2026-11-19T10:30:42.123456789Z'),
                                                        query_fixture_date('2026-11-19T11:00:00.000000001Z'))
end

Then('the message filter should clear while the {string} interval stays applied') do |range|
  expect(@response).to keep_log_time_bounds(@empty_message_search)
  if range == 'fixed'
    expect(@response).to show_selected_logs(@query_service, @expected_query_records, @query_receipt_windows)
    expect(@response).to show_custom_log_range(@query.slice('start_time', 'end_time'))
  else
    expect(@response).to show_log_messages(Einblick::Site::ARRIVING_MESSAGE).and offer_log_search_window('15m')
  end
end

Then('activity should report an invalid search') do
  expect(@log_activity).to show_activity_error(400, 'broken link')
end

Then('the full Logs view should reject the dates with HTTP 400') do
  expect(@response).to show_log_view('full', 'en', 400).and show_log_outcome('invalid dates', 'en')
end

Then('the activity chart should count both logs in the displayed interval') do
  expect(@log_activity).to show_activity_counts([2], @response)
end

Then('the new log should appear in a refreshed {string} window of {int} hours') do |preset, hours|
  expect(@search_before_arrival).to show_log_messages
  expect(@response).to show_log_messages(Einblick::Site::ARRIVING_MESSAGE)
  expect(@response).to preserve_recent_window(preset, hours * 3600, @search_time, @arrival_filters, @search_layout)
end

Then('the new log should appear in the last 15 minutes') do
  expect(@search_before_arrival).to show_log_messages
  expect(@response).to show_log_messages(Einblick::Site::ARRIVING_MESSAGE)
  expect(@response).to preserve_recent_window('15m', 900, @search_time, @arrival_filters, 'full')
end

Then('clearing the filter should keep the exact time bounds') do
  expect(@cleared_search).to keep_log_time_bounds(@empty_message_search)
end

Then('the next search should show the new log in a refreshed one-hour window') do
  expect(@response).to show_log_messages(Einblick::Site::ARRIVING_MESSAGE)
  expect(@response).to preserve_recent_window('1h', 3600, @search_time, @cleared_filters, 'full')
end

Then('the saved time range should be applied') do
  expect(@response).to show_custom_log_range(@saved_time_range)
end

Then('I should see no matching logs') do
  expect(@response).to show_log_outcome('empty', 'en')
end

Then('the Custom search should use the exact bounds {string} and {string}') do |start_time, end_time|
  bounds = { 'start_time' => query_fixture_date(start_time), 'end_time' => query_fixture_date(end_time) }
  expect(@response).to show_custom_log_range(bounds)
end

Then('the {string} log view and activity chart should use {string}') do |layout, language|
  expect(@response).to show_log_view(layout, language, 200)
  expect(@log_activity).to show_localized_log_activity(language)
end

Then("I should see the selected service's log messages and exact event times") do
  expect(@response).to show_selected_logs(@query_service, @expected_query_records, @query_receipt_windows)
end

Then("the later query should show the selected service's log messages and exact event times") do
  expect(@response).to show_selected_logs(@query_service, @expected_query_records, @query_receipt_windows)
end

Then('I should only see the log message {string} with severity {string}') do |message, severity|
  expect(@response).to show_log_messages(message).and show_log_severity(severity)
end

Then('the results should keep the exact range and the link should preserve the submitted filters') do
  expect(@response).to preserve_log_filters(@query.merge(@browser_filters))
end

Then('I should see the original message, service and typed log details as text') do
  expect(@response).to show_literal_log(@query_service, Einblick::Site::MARKUP_MESSAGE, Einblick::Site::MARKUP_TERM)
end

Then('I should see an empty result and be able to clear the message search') do
  expect(@empty_message_search).to show_empty_message_search
end

Then('the {string} view should show warnings in the same time range for the selected service') do |layout|
  expect(@response).to show_log_view(layout, 'en', 200).and preserve_log_filters(@query.merge('severity' => 'WARN'), layout)
  expect(@response).to show_log_messages("literal %_ ' OR 1=1 --").and show_log_severity('WARN (INFO)')
end

Then('I should see German labels for their details and the original blank values') do
  expect(@response).to show_blank_log_details('Keine Meldung', [" \t", ''])
end

Then('the inspector should show {string} as {string} and the duration as {string}') do |label, status, duration|
  expect(@response).to show_log_request(label, status, duration)
end

Then('I should see each matching log once in newest-first order') do
  expect(@site_pages).to show_log_pages(@query_service, @expected_query_records, @query_receipt_windows, [2, 2, 1])
end

Then('the full pages should show {string} followed by {string} in the same filtered search') do |first_message, next_message|
  filters = @query.except('start_time', 'end_time')
  expect(@native_pages.first).to preserve_recent_window('15m', 900, @preset_started..@preset_finished, filters, 'full')
  expect(@native_pages).to continue_full_page_log_search(first_message, next_message)
end

Then('reloading should show the new matching log in a refreshed 15-minute window') do
  expect(@response).to show_log_messages(Einblick::Site::PAGED_ARRIVAL_MESSAGE)
  expect(@response).to preserve_recent_window('15m', 900, @search_time, @query.except('start_time', 'end_time'), 'full')
end

Then('I should see the matching trace with the same time range and filters') do
  filters = @query.merge(Einblick::Site::RELATED_LOG_FILTERS, 'trace_id' => Einblick::Site::FIXTURE_TRACE_ID)
  expect(@response).to show_related_log_search(filters).and show_log_messages('same-time first').and exhaust_log_search
end

Then('reloading the related search should keep the exact interval') do
  expect(@response).to keep_log_time_bounds(@related_log_source)
  expect(@related_log_reloaded).to keep_log_time_bounds(@related_log_source)
end

Then('the inspector should distinguish observation time from receipt time and show the exact timestamps') do
  expect(@response).to show_log_time_fallbacks(@expected_query_records, @query_receipt_windows)
end

Then('the {string} view should show {string} in {string} with HTTP {int}') do |layout, outcome, language, status|
  expect(@response).to show_log_view(layout, language, status).and show_log_outcome(outcome, language)
end

Then('the failed query should show that log storage is unavailable in German') do
  expect(@unavailable_response).to show_log_view('partial', 'de', 503).and show_log_outcome('unavailable', 'de')
end

Then('the {string} response should show the Spanish log timeout with HTTP {int}') do |layout, status|
  expect(@response).to show_log_view(layout, 'es', status).and show_browser_timeout("/logs?#{URI.encode_www_form(@query)}", layout)
end

Then('the recovered log search should keep the selected service and its matching records') do
  expect(@retried_logs).to show_investigation_selection('service' => @query_service)
    .and show_selected_logs(@query_service, @expected_query_records, @query_receipt_windows)
end

Then('each view should show its Spanish timeout with HTTP 503') do
  @expired_views.each do |view, response|
    path = view.fetch('path')
    method = view.fetch('method')
    layout = method == 'GET' && URI(path).path.count('/') == 1 ? 'full' : 'partial'
    expect(response).to show_browser_timeout(path, layout), "#{method} #{path} did not show its timeout"
    expect(response).to show_log_view(layout, 'es', 503) if path == '/logs'
    expect(response).to show_trace_view(layout, 'es', 503) if path.start_with?('/traces?trace_id=')
    expect(response).to limit_custom_dates_to(@cutoff_range) if layout == 'full'
  end
end

Then('submitting the saved trace form without its trace ID should keep the original time range') do
  expect(@retried_trace_search).to show_browser_timeout('/traces?trace_id=', 'full')
  expect([@saved_trace_page, @retried_trace_search]).to all(preserve_expired_custom_dates(@saved_trace_bounds))
end

Then('each malformed search should return HTTP 400') do
  @malformed_searches.each { |search, response| expect(response.code).to eq(400), search.fetch('link') }
end

Then('each retry should succeed with its expected filters') do
  @recovered_searches.each do |search, response|
    expected = URI.decode_www_form(search.fetch('expected filters')).to_h
    expect(response).to show_investigation_selection(expected)
  end
end

Then('the {word} filters and results should appear together') do |view|
  expect(@response).to show_complete_search(view.downcase)
end
