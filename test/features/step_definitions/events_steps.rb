# frozen_string_literal: true

When('two producers deliver a {string} event with the same ID and one retries') do |action|
  retain_deployment_deliveries(action)
end

When('a producer submits unsigned, unsupported, inconsistent, valid and conflicting deliveries') do
  reject_deployment_deliveries
end

When('a producer sends a deployment while event storage is unavailable') do
  deliver_without_event_storage
end

When('I open Events and submit a deployment without webhook signing configured') do
  deliver_without_event_hooks
end

When('the service acknowledges two deployments a week apart and restarts with a shorter retention window') do
  expire_deployments_locally
end

Then('each delivery succeeds and both producer records retain their deployment details') do
  expect(@delivery_codes).to all(be_between(200, 299))
  expect(@deployment_rows.map(&:first)).to contain_exactly(@deployment_event.fetch('source'), 'https://another.example/events')
  @deployment_rows.each do |row|
    source, id, type, occurred, received = row.first(5)
    expected = @deployment_event.fetch('data')
    expected = expected.merge('context' => expected.fetch('context').merge('source' => source))
    expect(id).to eq(@deployment_event.fetch('id'))
    expect(type).to eq(@deployment_event.fetch('type'))
    expect(occurred).to eq((Time.iso8601(@deployment_event.fetch('time')).to_r * 1_000_000_000).to_i)
    expect(received).to be_between(*[@delivery_started, @delivery_finished].map { |time| (time.to_r * 1_000_000_000).to_i })
    expect(row[5, 4]).to eq(
      ['checkout', 'production', 'https://infraops.example', 'pkg:oci/checkout@1.2.0']
    )
    expect(JSON.parse(row.last)).to eq(expected)
  end
end

Then('only the valid deployment is recorded') do
  expect(@rejected_codes.fetch(:unsigned)).to be_between(400, 499)
  expect(@rejected_codes.except(:unsigned)).to eq(
    unsupported: 400, newer: 400, older_spec: 400, inconsistent: 400, malformed: 400
  )
  expect(@valid_delivery_code).to be_between(200, 299)
  expect(@conflicting_delivery_code).to eq(409)
  expect(@deployment_rows.map { |row| JSON.parse(row.last) }).to eq([@deployment_event.fetch('data')])
end

Then('the service reports a failed delivery and records no deployment') do
  expect(@failed_delivery_code).to eq(503)
  expect(@deployment_rows).to be_empty
end

Then('deployment history should be available and no deployment should be recorded') do
  expect(@deployment_search).to show_localized_events('Events', 'Deployment activity', 'Environment', 'en')
  expect(@delivery_code).to eq(405)
  expect(@deployment_rows).to be_empty
end

Then('only the recent deployment remains on disk') do
  expect(@deployment_rows.map { |row| JSON.parse(row.last) }).to eq([@retained_deployment.fetch('data')])
end
