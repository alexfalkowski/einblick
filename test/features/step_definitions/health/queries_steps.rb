# frozen_string_literal: true

When('a client calls {word} over HTTP without a token') do |method|
  request_query(method, {})
end

When('a client calls ListMetrics over HTTP with the wrong secret') do
  request_query('ListMetrics', { 'authorization' => "Bearer einblick_test_B#{'A' * 42}" })
end

When('a client calls ListMetrics over HTTP after removing its token from the HTTP registry') do
  query_with_revoked_token
end

When('a client calls ListMetrics over HTTP with a valid token for an unlisted subject') do
  query_with_unlisted_subject
end

When('the client exports logs without a token while gRPC authentication is enabled') do
  export_without_required_token
end

When('the server starts without the HTTP token configuration') do
  start_without_query_token
end

When('the server starts without query concurrency') do
  start_with_query_concurrency(nil)
end

When('the server starts with query concurrency set to {int}') do |limit|
  start_with_query_concurrency(limit)
end

Then('the HTTP query should be rejected as unauthenticated') do
  expect(@response).to have_attributes(code: 401, body: "http: unauthorized\n")
end

Then('the HTTP query should be forbidden') do
  expect(@response).to have_attributes(code: 403, body: "http: forbidden\n")
end

Then('startup should fail query token validation') do
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include("failed on the 'opaque_query_tokens' tag")
end

Then('startup should fail query concurrency validation') do
  expect(@startup_status).not_to be_success, @startup_output
  expect(@startup_output).to include('Queries.Concurrency', "failed on the 'gt' tag"), @startup_output
end
