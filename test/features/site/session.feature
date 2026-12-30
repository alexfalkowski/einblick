@site
Feature: Sign in to investigate telemetry
  Scenario: Protect every investigation and in-page request
    When I request the investigation pages and fragments without signing in
    Then the pages should redirect to sign-in without returning telemetry
    And the in-page requests should redirect the whole window to sign-in

  Scenario: Sign out of the current browser session
    Given signing in has taken me to Logs with a sign-out button
    When I sign out and reuse the old session
    Then I should return to sign-in and lose access to Logs

  Scenario: Reject incorrect credentials without granting access
    When I try an unknown username and an incorrect password
    Then neither attempt should sign me in or reveal which field was wrong

  Scenario: Require a CSRF proof for each browser write
    When I omit the proof on sign-in, search and sign-out
    Then all three requests should be forbidden and the signed-in session should still work

  Scenario: Deny access without a session store
    When I open Logs with the session store disabled
    Then the site should deny access without offering sign-in

  Scenario: Deny access without a grant
    When I sign in with an account without a Logs grant
    Then the site should refuse to show Logs

  Scenario: Open the localized sign-in form before gaining access
    When I open sign-in in Spanish without a session
    Then I should see the Spanish sign-in form without a sign-out button
    And the page should serve versioned assets and the Einblick tab icon
