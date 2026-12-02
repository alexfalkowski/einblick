# frozen_string_literal: true

Given('an acknowledged trace has instrumentation scope {string}') do |scope|
  acknowledge_sql_trace(scope)
end

When("I search for that trace's operation") do
  search_for_trace_operation
end

Then('its result should show a SQL badge for {string}') do |scope|
  expect(@response).to show_sql_trace_badge(scope)
end
