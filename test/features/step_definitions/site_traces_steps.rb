# frozen_string_literal: true

Given('an acknowledged log correlates with the distributed trace') do
  acknowledge_correlated_log
end

Given('a retained trace has spans with these parents in chronological order') do |table|
  acknowledge_trace_ancestry(table.hashes)
end

Given('an acknowledged child span matches that operation without its root') do
  acknowledge_child_without_root
end

Given('a third matching root starts in the next activity bucket') do
  acknowledge_root_in_next_bucket
end

Given('two traces for the same operation have UNSET and ERROR roots') do
  acknowledge_roots_with_different_statuses
end

Given('I bookmarked it from a one-hour trace search') do
  bookmark_trace_from_hour_search
end

Given('I bookmarked the trace ID submitted from a rolling one-hour search') do
  bookmark_trace_from_rolling_form
end

When('I investigate that trace in a {string} view with browser languages {string}') do |layout, languages|
  investigate_trace(layout, languages)
end

When('I open its drawer from a one-result search and reopen the trace link') do
  open_trace_from_paged_search
end

When('I open the drawer for a trace ID with no retained spans') do
  @trace_id = SecureRandom.hex(16)
  @response = site_client.submit('/traces', { 'trace_id' => @trace_id }, 'en')
end

When('I restart Einblick and open its startup migration trace') do
  open_startup_migration_trace
end

When('I reopen both bookmarks with a {int}-minute search limit') do |minutes|
  reopen_trace_bookmarks(minutes)
end

When('I search both pages for {string} and switch views for it and {string}') do |service, peer|
  investigate_trace_services(service, peer)
end

When('I reopen a recent Traces search link') do
  reopen_rolling_trace_search
end

When('I follow the log to its trace and back to related logs') do
  follow_trace_from_log
end

When('I open Metrics from the related logs and choose a configured service') do
  choose_dashboard_from_related_logs
end

When('I search for the operation with one trace per page') do
  trace_activity_for_operation
end

When('I switch views with a rolling range selected') do
  switch_recent_views
end

When('I submit a trace lookup with an expired query budget in the {string} view') do |layout|
  submit_trace_with_expired_budget(layout)
end

When('I select UNSET for the operation search') do
  trace_activity_for_operation('STATUS_CODE_UNSET')
end

When('I search the operation with minimum duration {string}') do |duration|
  filter_by_span_duration(duration)
end

When('I search for the operation with minimum durations {string} and {string}') do |first, second|
  @duration_searches = [first, second].map do |duration|
    investigate_trace('partial', 'en', 'operation' => @operation, 'min_duration' => duration)
  end
end

When('I reopen its trace link with an expired search interval') do
  reopen_trace_with_expired_search
end

When("the log's trace link times out and I submit Search after recovery") do
  retry_log_trace_after_timeout
end

When('a trace ID lookup times out and I clear the ID and edit both dates after recovery') do
  edit_dates_after_lookup_timeout
end

Then('the waterfall should show all spans in chronological order across sources') do
  expect(@response).to show_trace_spans(@trace_records.sort_by(&:start_time_unix_nano))
end

Then('the waterfall depths should be {string}') do |depths|
  expect(@response).to show_waterfall_depths(depths.split(', '))
end

Then('only span {int} should have a missing-parent label') do |index|
  expect(@response).to mark_missing_parents([index])
end

Then('the {string} trace view should use {string} with heading {string}') do |layout, language, heading|
  expect(@response).to show_trace_view(layout, language, 200).and show_trace_heading(heading)
end

Then('the original span names and event should be displayed as text') do
  expect(@response).to show_trace_spans(@trace_records).and show_escaped_trace_content(@trace_records.first.name)
end

Then('I should see the span attributes, source, timing and status') do
  expect(@response).to show_span_details(@trace_records.first, @trace_request.resource_spans.first)
end

Then('the waterfall ruler should read {string}, {string}, and {string}') do |start, midpoint, finish|
  expect(@response).to show_waterfall_ticks([start, midpoint, finish])
end

Then('both views should show every span in order within the saved search context') do
  expect(@trace_drawer).to show_trace_view('partial', 'en', 200).and show_trace_spans(@trace_records)
  expect(@trace_reloaded).to show_trace_spans(@trace_records).and apply_trace_range(@trace_range)
end

Then('the empty trace message should explain the search scope and offer related logs for that ID') do
  expect(@response).to show_trace_view('partial', 'en', 200)
  message = Nokogiri::HTML5(@response.body).at_css('.trace-inspector [role="status"]')
  expect(message.at_css('code').text).to eq('404')
  expect(message.at_css('h2').text).to eq('No spans found for this trace')
  expect(message.at_css('p').text).to eq('Searched all services across the full retention period.')
  link = URI(message.at_css('a.related-logs')['href'])
  expect(link.path).to eq('/logs')
  expect(URI.decode_www_form(link.query).to_h).to include('trace_id' => @trace_id)
end

Then('the migration waterfall should show DuckDB queries and their result rows under the migration span') do
  expect(@response).to show_startup_migration_waterfall
end

Then('the spans should share their source details and related-logs link') do
  expect([@trace_drawer, @trace_reloaded]).to all(share_trace_details)
end

Then('the saved trace should leave the search results in place') do
  expect(@trace_reloaded).to keep_trace_search_under_lookup
end

Then('its request summary should include both the span lookup and the search') do
  request_id = @trace_reloaded.headers.fetch(:request_id)
  duration = match(/\A\d.*s\z/)
  wait.for { local_diagnostics(@receipt_offset).select { |record| record['request_id'] == request_id } }.to contain_exactly(
    a_hash_including('system' => 'http', 'component' => 'traces', 'records' => 1, 'spans' => @trace_records.size,
                     'query_duration' => duration, 'lookup_duration' => duration)
  )
end

Then('the reapplied Traces range should be the last fifteen minutes') do
  expect(@response).to apply_recent_trace_range('15m', 900)
end

Then('the linked trace and logs should keep the original trace and exact range') do
  expect(@linked_trace).to show_trace_spans(@trace_records).and apply_trace_range(@log_range)
  expect(@linked_logs).to have_trace_log_results(@log_range, @log_filters)
end

Then('the Metrics service picker and selected dashboard should keep the original interval') do
  expect(@metrics_picker).to show_uncatalogued_service(@log_filters.fetch('service')).and apply_trace_range(@log_range)
  expect(@selected_dashboard).to show_query_tab('metrics', 'web').and apply_trace_range(@log_range)
  expect(@selected_dashboard).to show_empty_metrics_selection
end

Then('switching from Logs to Traces and back should keep {string} and its exact time range') do |service|
  traces, logs = @service_views.fetch(service)
  expect(traces).to show_query_tab('traces', service).and apply_trace_range(@trace_range)
  expect(logs).to show_query_tab('logs', service).and apply_trace_range(@trace_range)
end

Then('both searches should show records from {string}') do |service|
  expect(@service_searches).to all(show_service_results(service))
end

Then('I should see one root span with the activity chart') do
  expect(@trace_activity_page).to show_trace_row_with_activity('e01-client')
end

Then('I should see how sampling affects the results and activity') do
  expect(@trace_activity_page).to show_trace_sampling_notice
end

Then('Trace activity should count two matching roots in the first bucket and one in the next') do
  expect(@trace_activity_fragment.headers[:einblick_view]).to eq('traces-activity')
  expect(@trace_activity_page).to count_distinct_trace_activity(3).and show_activity_counts([2, 1], @trace_activity_page)
  expect(@trace_activity_fragment).to count_distinct_trace_activity(3).and show_activity_counts([2, 1], @trace_activity_page)
  expect(@trace_activity_partial).to count_distinct_trace_activity(3)
end

Then('refreshing should show the same trace page and activity buckets') do
  expect(@trace_activity_partial).to show_same_trace_page_and_activity(@trace_activity_page)
end

Then('both views should keep the rolling range and its exact applied bounds') do
  expect(@recent_from_logs).to show_rolling_trace_controls('15m')
  expect(@recent_back_to_logs).to show_rolling_trace_controls('15m')
  expect(@recent_back_to_logs).to apply_same_trace_range(@recent_from_logs)
end

Then('the {string} view should show a Spanish trace timeout with HTTP {int}') do |layout, status|
  expect(@response).to show_trace_view(layout, 'es', status).and show_browser_timeout('/traces', layout)
end

Then('I should see the matching unset root span and one trace counted in activity') do
  expect(@trace_activity_page).to show_filtered_trace_status('STATUS_CODE_UNSET').and explain_unset_span_status
  expect(@trace_activity_fragment).to count_distinct_trace_activity(1)
  expect(@trace_activity_partial).to count_distinct_trace_activity(1)
end

Then('the duration filter should be {string} and show {int} matching traces') do |duration, count|
  expect(@response).to show_trace_duration_results(duration, count)
end

Then('both searches should link to the same two traces with minimum duration {string}') do |duration|
  expect(@duration_searches).to share_trace_links_with_duration(duration)
end

Then('I should see the retained spans over the expired search') do
  expect(@response.code).to eq(200)
  expect(@response).to show_trace_spans(@trace_records).and apply_trace_range(@trace_range)
  expect(@response).to explain_unavailable_trace_search('This time range is outside local trace retention.')
end

Then('each bookmark should show the retained spans, its original interval and the search limit message') do
  [[@fixed_bookmark_page, @fixed_bookmark_range], [@rolling_bookmark_page, @rolling_bookmark_range]].each do |page, range|
    expect(page.code).to eq(200)
    expect(page).to show_trace_spans(@trace_records).and apply_trace_range(range)
    expect(page).to explain_unavailable_trace_search('This time range exceeds the search limit.')
  end
end

Then("the rolling bookmark's trace permalink and related logs should keep its displayed interval") do
  expect(@rolling_bookmark_page).to link_trace_context(@trace_id, @rolling_bookmark_range)
end

Then('the trace lookup should have timed out before the retry') do
  expect(@timed_out_trace.code).to eq(503)
  expect(@timed_out_trace.headers[:einblick_query_error]).to eq('timeout')
end

Then('the trace search should use the edited dates') do
  expect(@response.code).to eq(200)
  expect(@response).to apply_trace_range(@edited_range)
end
