# frozen_string_literal: true

Given('these acknowledged deployments') do |deployments|
  acknowledge_deployment_timeline(deployments.hashes)
end

Given('an acknowledged deployment of {string} near the local retention cutoff') do |service|
  acknowledge_deployment_near_cutoff(service)
end

When('I open Events from Logs for {string} and search {string} one deployment at a time') do |service, environment|
  browse_deployment_timeline(service, environment)
end

When('I change the environment in a saved continuation link') do
  change_environment_in_continuation
end

When('I inspect a deployment activity bucket and continue the search in place') do
  inspect_deployment_activity
end

When('I inspect that deployment from a search across the cutoff and follow its investigation links') do
  investigate_deployment_near_cutoff
end

When('I open an Events range entirely outside local retention') do
  open_expired_deployment_search
end

When('I open Events with browser languages {string}') do |languages|
  open_events_in_language(languages)
end

When('I submit the same Events search with and without access to local event storage') do
  compare_deployment_search_availability
end

Then('Events should show only these deployments once, newest first') do |deployments|
  expect(@events_from_logs).to show_events_for_selection(@deployment_service, @deployment_bounds)
  expect(@deployment_pages).to show_deployment_timeline(
    deployments.hashes, @deployment_anchor, @deployment_service, @deployment_environment
  )
end

Then('the modified link should be rejected') do
  expect(@changed_deployment_page).to show_rejected_deployment_continuation
end

Then('deployment activity should count {int} matches across pages') do |total|
  expect(@deployment_pages).to all(show_deployment_activity(total))
  expect(@deployment_fragment).to show_deployment_activity(total)
  expect(@deployment_continuation).to show_deployment_continuation
end

Then('the selected deployment activity bucket should keep the service and environment') do
  filters = { 'service' => @deployment_service, 'environment' => @deployment_environment, 'page_size' => '1' }
  expect(@deployment_bucket_page).to show_selected_deployment_activity(@deployment_bucket, filters)
end

Then('the deployment details should show its source, identity and exact timestamps') do
  expect(@deployment_search).to show_partial_range_in_title('Events')
  expect(@deployment_details).to show_deployment_details(@deployment, @deployment_receipt_range)
end

Then("{string} should show partial coverage for the event's service and exact search bounds") do |views|
  expect(@deployment_links.keys).to eq(views.split(', '))
  selection = @deployment_bounds.merge('service' => @deployment.fetch('subject'))
  @deployment_links.each do |view, (href, response)|
    expect(URI(href).path).to eq("/#{view.downcase}")
    expect(URI.decode_www_form(URI(href).query).to_h).to eq(selection)
    expect(response).to show_partial_range_in_title(view).and show_investigation_selection(selection)
  end
end

Then('Events should report that the time range has expired') do
  expect(@deployment_search).to show_deployment_search_outcome(410, 'This time range is outside local event retention.')
end

Then('I should see the {string} page with {string} and its {string} filter in {string}') do |heading, activity, environment, language|
  expect(@deployment_search).to show_localized_events(heading, activity, environment, language)
end

Then('Events should distinguish a successful empty search from storage unavailability') do
  fragment = have_attributes(headers: include(einblick_view: 'events-results'))
  expect([@empty_deployment_search, @unavailable_deployment_search]).to all(fragment)
  expect(@empty_deployment_search).to show_deployment_search_outcome(200, 'No deployment events match this search.')
  expect(@unavailable_deployment_search).to show_deployment_search_outcome(503, 'Deployment events are temporarily unavailable.')
end
