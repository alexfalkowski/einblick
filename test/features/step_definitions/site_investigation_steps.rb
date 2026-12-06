# frozen_string_literal: true

Given('one worker reports only logs, one reports only spans, and one reports both') do
  prepare_reporting_instances
end

When('I select {string} in the {word} instance picker and then clear it') do |worker, page|
  select_reporting_instance(page, worker)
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
