# frozen_string_literal: true

When('the server starts without query concurrency') do
  start_with_query_concurrency(nil)
end

When('the server starts with query concurrency set to {int}') do |limit|
  start_with_query_concurrency(limit)
end

Then('startup should fail query concurrency validation') do
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('Queries.Concurrency', "failed on the 'gt' tag"), @startup_output
end
