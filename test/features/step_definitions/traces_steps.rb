# frozen_string_literal: true

Given('a trace with an empty parent status and no child status') do
  prepare_trace_statuses
end

Given('a trace export with invalid spans') do
  prepare_invalid_trace
end

Given('a client trace has been exported with its active trace context') do
  export_with_trace_context
end

Given('the service has acknowledged a trace export for backup') do
  prepare_trace_snapshot
end

Given('acknowledged spans that share their resource and scope') do
  acknowledge_shared_trace_headers
  expect(@response).to be_a(Einblick::OTLP.response_type('traces')).and(have_attributes(partial_success: nil))
end

Given('new spans that share their resource and scope') do
  prepare_shared_trace_headers
end

When('a browser request continues that trace in Einblick') do
  request_favicon_with_trace_context
end

When('the child is exported twice before a batch containing its changed copy and the parent') do
  export_trace_replays
end

When('the client replays both spans unchanged') do
  replay_unchanged_trace
end

When('the client swaps the two statuses and sends the changed spans alone and with the originals') do
  replay_trace_statuses
end

When('the client exports traces while the database cannot commit') do
  export_trace_without_writable_disk
end

When('the client sends a span with a {int}-byte parent ID alone and then with its valid child') do |length|
  export_trace_with_malformed_parent_id(length)
end

When('the client retries the rejected span with its parent ID cleared') do
  retry_trace_with_corrected_parent_id
end

When('the service restarts and reopens the trace storage') do
  reopen_trace_storage
end

When('the operator checks the stored trace') do
  inspect_trace_storage
end

When('the operator restores the latest snapshot and the client replays the trace') do
  restore_trace_snapshot
end

When('the operator restores a snapshot from before trace persistence') do
  restore_log_only_snapshot
end

When('the client replays them with a mixture of original and changed headers') do
  replay_mixed_trace_headers
end

When('the client exports each span separately') do
  export_spans_separately
end

Then('the four spans should reference two resources and two scopes') do
  expect(stored_trace_header_counts).to eq([4, 2, 2])
end

When('the client sends them and their copies with mixed headers in one export') do
  export_mixed_trace_headers
end

When('one export contains invalid, valid and identical spans plus copies with changed times, events, resources or scopes') do
  export_new_span_copies
end

Then('the child exports should succeed and only the changed copy should be rejected') do
  expect(@trace_replays).to all(be_a(Einblick::OTLP.response_type('traces')).and(have_attributes(partial_success: nil)))
  expect(@response).to be_a(Einblick::OTLP.response_type('traces'))
  expect(@response.partial_success).to have_attributes(
    rejected_spans: 1,
    error_message: 'traces: Span content differs from the retained span with the same trace and span IDs.'
  )
end

Then('the trace rejection should explain the invalid IDs and timestamps') do
  expect(@response.details).to include('Trace IDs must be 16 bytes and span IDs must be 8 bytes.',
                                       'Start and end timestamps are required.', 'End must be at or after start.')
end

Then('the malformed-only export should fail with an invalid parent ID diagnostic') do
  expect(@malformed_parent_response).to be_a(GRPC::InvalidArgument)
  expect(@malformed_parent_response.details).to include('Parent span IDs must be empty or 8 bytes.')
end

Then('the mixed export should reject only the malformed span') do
  expect(@mixed_parent_response).to be_a(Einblick::OTLP.response_type('traces'))
  expect(@mixed_parent_response.partial_success).to have_attributes(
    rejected_spans: 1, error_message: a_string_including('Parent span IDs must be empty or 8 bytes.')
  )
end

Then('lookup should show the original spans and Einblick\'s export and browser spans') do
  expected = [*@trace_records.map(&:name), Einblick::Traces::EXPORT_OPERATION, 'sql.conn.begin_tx', 'GET /favicon.ico']
  wait_for_retained_spans(*expected)
end

Then('trace search should show only the client export') do
  expect(recent_trace_exports).to contain_exactly(have_attributes(trace_id: @trace_id))
end

Then('the complete trace should be stored once') do
  receipt_end = @trace_acknowledged_ns || Process.clock_gettime(Process::CLOCK_REALTIME, :nanosecond)
  expect(@stored_spans).to have_stored_trace_export(@request, @export_started_ns..receipt_end)
end

Then('none of the exported spans should be on disk') do
  expect(@stored_spans).to be_empty
end

Then('the covered trace should have expired from the original volume') do
  expect(@live_spans_after_backup).to be_empty
end

Then('only the two copies with changed status presence should be rejected') do
  conflict = 'traces: Span content differs from the retained span with the same trace and span IDs.'
  expect(@changed_status_response).to be_a(GRPC::InvalidArgument)
  expect(@changed_status_response.details).to eq(conflict)
  expect(@response).to be_a(Einblick::OTLP.response_type('traces'))
  expect(@response.partial_success).to have_attributes(
    rejected_spans: 2, error_message: conflict
  )
end

Then('only the spans with changed headers should be rejected') do
  expect(@response).to be_a(Einblick::OTLP.response_type('traces'))
  expect(@response.partial_success).to have_attributes(
    rejected_spans: 4, error_message: 'traces: Span content differs from the retained span with the same trace and span IDs.'
  )
end

Then('only the invalid and conflicting copies should be rejected') do
  expect(@response).to be_a(Einblick::OTLP.response_type('traces'))
  expect(@response.partial_success).to have_attributes(
    rejected_spans: 5,
    error_message: a_string_including('End must be at or after start.', 'Span content differs from the retained span')
  )
end
