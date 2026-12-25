# frozen_string_literal: true

Given('one worker reports only logs, one reports only spans, and one reports both') do
  prepare_reporting_instances
end

Given('a service reports correlated telemetry and requests from other sources') do
  prepare_linked_requests
end

Given('a worker reports repeated operations alongside other services, instances and protocols') do
  prepare_operation_search
end

When('I select {string} in the Operation picker on the next page and then clear it') do |operation|
  switch_trace_operation(operation)
end

When('I select {string} in the {word} instance picker and then clear it') do |worker, page|
  select_reporting_instance(page, worker)
end

When('I open the gRPC bucket for instance {string}') do |instance|
  select_request_bucket('grpc', 2, instance)
end

When('I open a gRPC bucket without selecting an instance') do
  select_request_bucket('grpc', 2)
end

When('I follow the bucket to Logs') do
  @response = @bucket_logs = follow_query_tab(@response, 'logs')
end

When('I switch from those logs to Traces') do
  @response = follow_query_tab(@bucket_logs, 'traces')
end

When("I open the selected log's trace") do
  @response = follow_site_link(@bucket_logs, '.details-timing .open-trace')
end

When('I follow the waterfall to related logs') do
  @response = follow_site_link(@response, '.trace-inspector .related-logs')
end

When('I return to Metrics from those related logs') do
  @response = follow_query_tab(@response, 'metrics')
end

When('I clear the protocol on the original log search') do
  @response = site_client.submit_query_form(@bucket_logs, 'en', edits: { 'protocol' => '' })
end

Then('the picker should offer only these root operations throughout the search') do |table|
  [@initial_search, @selected_search, @cleared_search].each do |response|
    links = Nokogiri::HTML5(response.body).css('details[data-operation-options]:not([hidden]) a[href]')
    expect(links.map(&:text)).to match_array(table.raw.flatten)
  end
end

Then('selecting and clearing the operation should keep the other filters and return to the first page') do
  expect(@selected_search).to show_exact_search_filters(@operation_filters.merge('operation' => 'POST /orders'))
  expect(@selected_search).to show_investigation_roots('POST /orders')
  expect(@cleared_search).to show_exact_search_filters(@operation_filters)
  expect(@cleared_search).to show_investigation_roots('POST /orders/preview')
end

Then('the picker should offer only {string} and {string} throughout the search') do |worker, shared|
  [@initial_search, @selected_search, @cleared_search].each do |response|
    expect(response).to suggest_instances([worker, shared])
  end
end

Then('selecting and clearing the worker should preserve the other search filters') do
  expect(@selected_search).to show_investigation_selection(@instance_filters)
  expect(@cleared_search).to show_exact_search_filters(@instance_filters)
end

Then('the selected Logs result should come from {string}') do |worker|
  expect(@selected_search).to show_investigation_selection('instance' => worker)
  expect(@selected_search).to show_investigation_logs("#{worker} request")
end

Then('the selected Traces result should come from {string}') do |worker|
  expect(@selected_search).to show_investigation_selection('instance' => worker)
  expect(@selected_search).to show_investigation_roots("#{worker} grpc root")
end

Then('the bucket should link to Logs and Traces for all instances') do
  expect(@response).to link_bucket_signals(@linked_selection)
end

Then('the dashboard instance field should be empty') do
  field = Nokogiri::HTML5(@response.body).at_css('input[name="instance"]#instance')
  expect(field).not_to be_nil
  expect(field['value'].to_s).to be_empty
end

Then('the bucket should link to Logs and Traces for the selected service, instance, protocol and interval') do
  expect(@response).to show_investigation_metrics('gRPC server')
  expect(@response).to show_investigation_selection(@linked_selection)
  expect(@response).to link_bucket_signals(@linked_selection)
end

Then('I should see only the selected gRPC request in that interval') do
  expect(@response).to show_investigation_selection(@linked_selection)
  expect(@response).to show_investigation_logs('selected gRPC request')
end

Then("I should see only the selected worker's gRPC root") do
  expect(@response).to show_investigation_selection(@linked_selection)
  expect(@response).to show_investigation_roots('worker-a grpc root')
end

Then('the waterfall should include the downstream span and keep the investigation filters') do
  expect(@response).to show_investigation_selection(@linked_selection)
  expect(@response).to show_trace_spans(@linked_spans)
end

Then('I should see only the selected gRPC request for that trace') do
  trace_id = @linked_spans.first.trace_id.unpack1('H*')
  expect(@response).to show_investigation_selection(@linked_selection.merge('trace_id' => trace_id))
  expect(@response).to show_investigation_logs('selected gRPC request')
end

Then('I should see the gRPC dashboard for the selected worker and interval') do
  expect(@response).to show_investigation_selection(@linked_selection)
  expect(@response).to show_investigation_metrics('gRPC server')
end

Then("all protocols should include the instance's unclassified log") do
  expect(@response).to show_investigation_selection(@linked_selection.except('protocol'))
  expect(@response).to show_investigation_logs('selected gRPC request', 'unclassified worker log', 'HTTP request')
end
