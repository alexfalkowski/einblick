# frozen_string_literal: true

Given('one worker reports only logs, one reports only spans, and one reports both') do
  prepare_reporting_instances
end

Given('a service reports correlated telemetry and requests from other sources') do
  prepare_linked_requests
end

When('I select {string} in the {word} instance picker and then clear it') do |worker, page|
  select_reporting_instance(page, worker)
end

When('I open the gRPC bucket for instance {string}') do |instance|
  select_grpc_bucket(instance, filters: { 'instance' => instance })
end

When('I open a gRPC bucket on a dashboard scoped to {string}') do |instance|
  with_dashboard_config(transports: %w[http grpc], resource_instance: instance) { select_grpc_bucket(instance) }
end

When('I follow the bucket to Logs') do
  @response = @bucket_logs = follow_query_tab(@response, 'logs')
end

When('I switch from those logs to Traces') do
  @response = follow_query_tab(@bucket_logs, 'traces')
end

When("I open the selected log's trace") do
  @response = follow_site_link(@bucket_logs, '.log-timing .open-trace')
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

Then('the picker should offer only {string} and {string} throughout the search') do |worker, shared|
  [@initial_search, @selected_search, @cleared_search].each do |response|
    expect(response).to suggest_instances([worker, shared])
  end
end

Then('selecting and clearing the worker should preserve the other search filters') do
  expect(@selected_search).to show_investigation_selection(@instance_filters)
  expect(@cleared_search).to show_cleared_instance_selection(@instance_filters)
end

Then('the selected Logs result should come from {string}') do |worker|
  expect(@selected_search).to show_investigation_selection('instance' => worker)
  expect(@selected_search).to show_investigation_logs("#{worker} request")
end

Then('the selected Traces result should come from {string}') do |worker|
  expect(@selected_search).to show_investigation_selection('instance' => worker)
  expect(@selected_search).to show_investigation_roots("#{worker} grpc root")
end

Then('the dashboard instance field should be empty') do
  field = Nokogiri::HTML5(@response.body).at_css('input[name="instance"]#instance')
  expect(field).not_to be_nil
  expect(field['value'].to_s).to be_empty
end

Then('the bucket should link to Logs and Traces for the selected service, instance, protocol and interval') do
  expect(@response).to show_investigation_selection(@linked_selection.except('instance'))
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
