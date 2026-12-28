# frozen_string_literal: true

Given('signing in has taken me to Logs with a sign-out button') do
  sign_in_to_logs
  expect(@sign_in.code).to eq(303)
  expect(@sign_in.headers).to include(location: '/logs', cache_control: 'no-store')
  expect(@logs_page).to show_log_view('full', 'en', 200)
  document = Nokogiri::HTML5(@logs_page.body)
  expect(document.at_css('form[action="/sign-out"][method="post"] button').text.strip).to eq('Sign out')
  expect(document.at_css('meta[name="csrf-token"]')['content']).not_to be_empty
end

When('I request the investigation pages and fragments without signing in') do
  request_anonymous_views
end

When('I sign out and reuse the old session') do
  sign_out_and_reuse_session
end

When('I try an unknown username and an incorrect password') do
  attempt_invalid_sign_ins
end

When('I omit the proof on sign-in, search and sign-out') do
  submit_without_proof
end

When('I open Logs with the session store disabled') do
  open_logs_without_sessions
end

When('I sign in with an account without a Logs grant') do
  open_logs_without_grant
end

When('I open sign-in in Spanish without a session') do
  open_sign_in_page('es')
end

Then('the pages should redirect to sign-in without returning telemetry') do
  @anonymous_pages.each do |path, page|
    expect(page.code).to eq(303), path
    expect(page.headers).to include(location: '/sign-in', cache_control: 'no-store')
    expect(page.body).to be_empty
  end
end

Then('the in-page requests should redirect the whole window to sign-in') do
  @anonymous_fragments.each do |path, fragment|
    expect(fragment.code).to eq(204), path
    expect(fragment.headers).to include(hx_redirect: '/sign-in', cache_control: 'no-store')
    expect(fragment.body).to be_empty
  end
end

Then('I should return to sign-in and lose access to Logs') do
  expect(@sign_out.code).to eq(303)
  expect(@sign_out.headers).to include(location: '/sign-in', cache_control: 'no-store')
  expect(@after_sign_out.code).to eq(303)
  expect(@after_sign_out.headers[:location]).to eq('/sign-in')
  expect(@after_sign_out_search.headers[:hx_redirect]).to eq('/sign-in')
end

Then('neither attempt should sign me in or reveal which field was wrong') do
  @rejections.each do |rejection, page|
    expect(rejection.code).to eq(401)
    expect(rejection.body).to be_empty
    expect(page.headers[:location]).to eq('/sign-in')
  end
end

Then('all three requests should be forbidden and the signed-in session should still work') do
  expect(@unverified_sign_in.code).to eq(403)
  expect(@unverified_search.code).to eq(403)
  expect(@unverified_sign_out.code).to eq(403)
  expect(@verified_search).to show_log_view('partial', 'en', 200)
end

Then('the site should deny access without offering sign-in') do
  expect(@logs_page.code).to eq(401)
  expect(@sign_in_page.code).to eq(404)
end

Then('the site should refuse to show Logs') do
  expect(@logs_page.code).to eq(403)
end

Then('I should see the Spanish sign-in form without a sign-out button') do
  expect(@sign_in_page.code).to eq(200)
  expect(@sign_in_page.headers).to include(content_language: 'es', cache_control: 'no-store')
  document = Nokogiri::HTML5(@sign_in_page.body)
  expect(document).to show_site_version(@sign_in_page.headers.fetch(:service_version), 'es')
  form = document.at_css('form[action="/sign-in"][method="post"]')
  expect(form.at_css('input[name="name"][autocomplete="username"]')).not_to be_nil
  expect(form.at_css('input[name="password"][type="password"][autocomplete="current-password"]')).not_to be_nil
  expect(form.at_css('button[type="submit"]').text).to eq('Iniciar sesión')
  expect(document.at_css('form[action="/sign-out"]')).to be_nil
end
