# frozen_string_literal: true

Given('an acknowledged trace crosses services and UTC midnight') do
  acknowledge_query_trace
end

Given('an acknowledged trace exceeds the configured search page limit') do
  acknowledge_query_trace(large: true)
end

Given('interleaved spans were exported separately from two resources sharing an instrumentation scope') do
  acknowledge_trace_with_shared_sources
end

Given('two acknowledged traces have multiple spans matching the operation') do
  acknowledge_traces_for_search
end

When('I page through traces with the matching operation') do
  page_trace_search
end

When('I narrow the operation search to error spans') do
  find_error_spans
end

When('I filter traces by one service, operation, duration and error status') do
  find_trace_by_span
end

When('I look up the retained trace over HTTP') do
  @trace_lookup = query_trace_http('GetTrace', { 'trace_id' => @trace_id })
end

When('I look up the trace on a replacement volume after snapshot restore') do
  query_trace_after_restore
end

When('I look up the trace with an expired query budget') do
  query_trace_with_expired_budget
end

Then('the lookup should return each resource and scope with its spans in start-time order') do
  expect(@trace_lookup).to have_queried_trace_context(@trace_request)
  roots, children = queried_spans.partition { |span| span.record.parent_span_id.empty? }
  expect(roots).to contain_exactly(have_attributes(parent_state: :PARENT_STATE_ROOT))
  expect(children).to all(have_attributes(parent_state: :PARENT_STATE_PRESENT))
end

Then('only a span matching every trace filter should produce a result') do
  parent = @trace_records.first
  seconds, nanos = (parent.end_time_unix_nano - parent.start_time_unix_nano).divmod(1_000_000_000)
  matching_span = have_attributes(
    trace_id: @trace_id, operation: parent.name, duration: have_attributes(seconds: seconds, nanos: nanos),
    status: :STATUS_CODE_ERROR
  )
  expect(@trace_matches.traces).to contain_exactly(matching_span)
  expect(@trace_misses.traces).to be_empty
end

Then('a minimum duration one nanosecond longer should exclude the matching span') do
  expect(@above_duration.traces).to be_empty
end

Then('each trace should appear once with its latest matching span') do
  expected = @search_traces.reverse.map do |records|
    have_attributes(trace_id: records.first.trace_id.unpack1('H*'), service: 'e01-peer', operation: @operation)
  end
  expect(@search_pages.map { |page| page.traces.size }).to eq([1, 1])
  expect(@search_pages.flat_map { |page| page.traces.to_a }).to match(expected)
  expect(@search_pages.last.next_page_token).to be_empty
end

Then('only the earlier error span from each trace should match the narrowed search') do
  expected = @search_traces.map do |records|
    have_attributes(trace_id: records.first.trace_id.unpack1('H*'), service: 'e01-client', status: :STATUS_CODE_ERROR)
  end
  expect(@error_spans.traces).to match_array(expected)
end

Then('the trace lookup should time out without returning any spans') do
  expect(@trace_timeout.code).to eq(504)
  expect(@trace_timeout.body).not_to include('"resources"')
end

Given('an acknowledged trace has an expired parent and a future child') do
  acknowledge_trace_across_retention
end

When('I look up the retained trace by ID') do
  lookup_retained_trace
end

Then('only the retained child and its missing-parent marker should be returned') do
  expect(queried_spans).to contain_exactly(have_attributes(record: @trace_records.last, parent_state: :PARENT_STATE_MISSING))
end

When('I look up a trace ID with no retained spans') do
  lookup_unknown_trace
end

Then('the lookup should return no spans') do
  expect(@trace_lookup.resources).to be_empty
end

When('I search the operation for each OTLP span status') do
  select_trace_statuses
end

Then('each result should identify a span with the requested status') do
  ok, unset = @search_traces.map { |records| records.first.trace_id.unpack1('H*') }
  expect(@status_results['STATUS_CODE_UNSET']).to contain_exactly(have_attributes(trace_id: unset, status: :STATUS_CODE_UNSET))
  expect(@status_results['STATUS_CODE_OK']).to contain_exactly(have_attributes(trace_id: ok, status: :STATUS_CODE_OK))
  expect(@status_results['STATUS_CODE_ERROR']).to contain_exactly(*[ok, unset].map do |id|
    have_attributes(trace_id: id, status: :STATUS_CODE_ERROR)
  end)
end

When('I search with unknown status and boundary durations') do
  request_invalid_trace_filters
end

Then('unsupported filters should be rejected and the largest duration accepted') do
  expect(@invalid_filters).to all(have_attributes(code: 400))
  expect(@max_duration.traces).to be_empty
end

Given('an acknowledged span lasts more than the signed nanosecond range') do
  acknowledge_long_span
end

When('I search with its exact duration as the minimum') do
  find_long_span
end

Then('the trace summary should return its exact duration') do
  seconds, nanos = @elapsed_ns.divmod(1_000_000_000)
  expect(@long_span_search.traces).to contain_exactly(have_attributes(duration: have_attributes(seconds: seconds, nanos: nanos)))
end
