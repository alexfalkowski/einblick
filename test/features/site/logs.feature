@site
Feature: Investigate recent logs in the browser
  Operators search acknowledged logs and inspect their original telemetry context.

  Scenario: Redirect only the home page to Logs
    When I open the Einblick home page
    And I open a mistyped page address
    Then I should be redirected to Logs
    And the mistyped page should return 404

  Scenario Outline: Recover from a missing page in the preferred browser language
    When I open a mistyped page address with browser languages "<preferences>"
    Then the missing page should show "<heading>" in "<language>" with a link labelled "<action>" to Logs

    Examples:
      | preferences     | language | heading              | action            |
      | de-AT, en;q=0.5 | de       | Seite nicht gefunden | Protokolle öffnen |
      | es-MX, en;q=0.5 | es       | Página no encontrada | Abrir registros   |
      | fr-CA, it;q=0.8 | en       | Page not found       | Open Logs         |

  Scenario: Return a browser fragment for a missing in-page search address
    When I submit an in-page search to a mistyped page address
    Then the missing search should offer to open Logs in a 404 fragment

  Scenario: Return the standard error to a client requesting protobuf JSON
    When a client requests a mistyped page address as protobuf JSON
    Then the mistyped page should return the standard 404 error

  Scenario: Open a POST-only address in a browser
    When I open the log query API address in a German browser
    Then I should see a German method error with a link to Logs and POST allowed

  Scenario: Recover from too many requests without losing the search
    When I reach the HTTP request limit while searching Logs
    Then the rate-limited page should show when to retry the same search
    And an in-page search should return a localized rate limit alert
    And a client requesting protobuf JSON should receive the standard rate limit error

  Scenario: Open recent logs after signing in
    When I open the Logs page and load its assets
    Then I should see the time presets and five severity choices on the Logs page
    And the page should serve versioned assets and the Einblick tab icon

  @site_catalog_search
  Scenario Outline: Replace a saved time range with a recent preset
    Given acknowledged logs for a configured service
    When I choose the "<preset>" time range
    Then the query link should preserve the "<preset>" window of <minutes> minutes ending now for the selected service

    Examples:
      | preset | minutes |
      | 15m    | 15      |
      | 1h     | 60      |
      | 3h     | 180     |
      | 6h     | 360     |
      | 12h    | 720     |
      | 24h    | 1440    |
      | 3d     | 4320    |
      | 7d     | 10080   |

  Scenario Outline: Search using the only preset within a short query limit
    When I choose "<preset>" with a <minutes>-minute query limit
    Then "<preset>" should be the only available preset and should search the last <minutes> minutes

    Examples:
      | preset | minutes |
      | Recent | 14      |
      | 15m    | 15      |

  @site_catalog_search
  Scenario: Preserve exact bounds when submitting a saved search
    Given acknowledged logs for a configured service
    When I submit the displayed search filters
    Then I should see the selected service's log messages and exact event times
    And the results should retain the original fractional seconds

  @site_catalog_search
  Scenario: Reopen and resubmit a custom search before paging
    Given acknowledged logs for a configured service
    When I reopen a custom time range, press Search, and continue to the next page
    Then the exact custom time range and matching logs should survive resubmission and paging

  Scenario: Resubmit a saved Custom search that overlaps retention without JavaScript
    When I reopen a saved Custom range that overlaps retention and press Search without JavaScript
    Then the native search should keep both exact saved bounds

  Scenario Outline: Show a clipped range beside the page title
    When I open and resubmit a range that overlaps local retention on "<view>"
    Then "<view>" should show Partial range beside its title and clear it for a recent search

    Examples:
      | view    |
      | Logs    |
      | Metrics |
      | Traces  |

  @site_catalog_search
  Scenario: Refresh rows and activity across the local retention cutoff
    Given acknowledged logs on both sides of the local retention cutoff
    When I submit the displayed search filters
    Then I should see only the retained log
    And the chart should count that log over the retained range of the results

  Scenario: Count matching logs across a bucket boundary in a paged search
    Given acknowledged matching logs immediately before and on a bucket boundary
    When I view activity for a message search displayed one log at a time
    Then the chart should count both matching logs in adjacent labelled buckets

  Scenario: Inspect an activity bucket clipped within a minute
    When I load activity for a range with clipped minute buckets
    Then the minute bucket tooltips should show enclosing minutes and their searches should keep the exact endpoints

  Scenario: Report invalid bounds when loading log activity
    When I request activity with invalid time bounds
    Then activity should report an invalid search

  @duckdb
  Scenario: Log standalone activity query outcomes for both signals
    When I request log and trace activity with normal and expired query budgets
    Then each activity query should log its duration and outcome

  @site_catalog_search
  Scenario Outline: Clear the message filter while editing custom dates
    Given acknowledged logs for a configured service
    When I edit the dates for a "<range>" search and clear its message filter
    Then the message filter should clear while the "<range>" interval stays applied

    Examples:
      | range   |
      | fixed   |
      | rolling |

  @site_catalog_search
  Scenario Outline: Search again after new logs arrive
    Given acknowledged logs for a configured service
    When I repeat a search for the "<range>" range after a new log arrives in the "<layout>" view
    Then the new log should appear in a refreshed "<preset>" window of <hours> hours

    Examples:
      | range   | layout  | preset | hours |
      | default | partial | 1h     | 1     |
      | 1h      | partial | 1h     | 1     |
      | 1h      | full    | 1h     | 1     |

  @site_catalog_search
  Scenario: Reload a recent search link after new logs arrive
    Given acknowledged logs for a configured service
    When I reload the "15m" search link after a new log arrives
    Then the new log should appear in the last 15 minutes

  @site_catalog_search
  Scenario: Clear a filter and refresh recent logs without htmx
    Given acknowledged logs for a configured service
    When I clear the message filter before rerunning a one-hour search after a new log arrives
    Then clearing the filter should keep the exact time bounds
    And the next search should show the new log in a refreshed one-hour window

  Scenario: Open a saved absolute range with no matching logs
    Given acknowledged searchable logs
    When I open a saved search from "2026-11-19T11:04:00Z" to "2026-11-19T11:04:04Z"
    Then the saved time range should be applied
    And I should see no matching logs

  Scenario Outline: Submit the Custom picker with native UTC input values
    Given acknowledged searchable logs
    When I submit Custom picker dates "<start>" and "<end>"
    Then the Custom search should use the exact bounds "<applied start>" and "<applied end>"

    Examples:
      | start               | end                 | applied start                  | applied end                    |
      | 2026-11-19T11:04:05 | 2026-11-19T11:04:05 | 2026-11-19T11:04:05.123456789Z | 2026-11-19T11:04:05.123456799Z |
      | 2026-11-19T11:04    | 2026-11-19T11:04:06 | 2026-11-19T11:04:00Z           | 2026-11-19T11:04:06Z           |

  Scenario: Reject a bookmark containing only picker inputs
    When I open a Logs link with UTC picker fields alone
    Then the full Logs view should reject the dates with HTTP 400

  Scenario Outline: Read logs in the preferred browser language
    Given acknowledged searchable logs
    When I investigate them in a "<layout>" view with browser languages "<preferences>"
    And I load activity for that search with browser languages "<preferences>"
    Then the "<layout>" log view and activity chart should use "<language>"
    And I should see the selected service's log messages and exact event times

    Examples:
      | layout  | preferences                   | language |
      | full    | fr-CA                         | en       |
      | partial | fr;q=oops                     | en       |
      | partial | en;q=0.3,es;q=0.6,de-CH;q=0.8 | de       |
      | full    | es-MX,en;q=0.5                | es       |

  Scenario Outline: Submit fixed filters and retain those filters in the query link
    Given acknowledged searchable logs
    When I submit the browser filters <filters>
    Then I should only see the log message "<message>" with severity "<displayed severity>"
    And the results should keep the exact range and the link should preserve the submitted filters

    Examples:
      | filters                                         | message                | displayed severity |
      | {"text":"%_"}                                   | literal %_ ' OR 1=1 -- | WARN (INFO)        |
      | {"severity":"ERROR"}                            | same-time second       | ERROR (INFO)       |
      | {"trace_id":"0102030405060708090a0b0c0d0e0f10"} | same-time first        | INFO               |

  Scenario: Inspect markup-like log content and its typed values as text
    Given an acknowledged log with markup-like content
    When I search for the literal markup in that message
    Then I should see the original message, service and typed log details as text

  @site_catalog_search
  Scenario Outline: Clear a message search with no matches
    Given acknowledged logs for a configured service
    When I clear a message search with no matches in the "<layout>" view
    Then I should see an empty result and be able to clear the message search
    And the "<layout>" view should show warnings in the same time range for the selected service

    Examples:
      | layout  |
      | partial |
      | full    |

  Scenario: Inspect logs with blank messages
    Given acknowledged logs with blank messages
    When I investigate them in a "full" view with browser languages "de"
    Then I should see German labels for their details and the original blank values

  Scenario Outline: Inspect the reported status and duration of a request
    Given an acknowledged "<protocol>" request log with status "<status>" and duration "235.055614ms"
    When I investigate it in the Logs page
    Then the inspector should show "<label>" as "<status>" and the duration as "235.06 ms"

    Examples:
      | protocol | status      | label       |
      | HTTP     | 200         | HTTP status |
      | gRPC     | Unavailable | gRPC status |

  Scenario: Continue a selected query in bounded pages
    Given acknowledged searchable logs
    When I read the selected logs in two-record pages
    Then I should see each matching log once in newest-first order

  @site_catalog_search
  Scenario: Search and page through filtered logs when htmx is unavailable
    Given acknowledged recent logs for a configured service with matching requests and other messages, severities and traces
    When I choose the last 15 minutes and follow Next page without htmx
    And I reload the paged search link after a matching log arrives
    Then the full pages should show "same-time first" followed by "first" in the same filtered search
    And reloading should show the new matching log in a refreshed 15-minute window

  Scenario: Find related logs from a later page
    Given acknowledged logs with related requests of different severities and messages
    When I find related logs from a later page of an active message and severity search
    Then I should see the matching trace with the same time range and filters

  Scenario: Reload related logs after opening them from a recent search
    Given acknowledged recent logs with matching requests and other messages, severities and traces
    When I find related logs from a 15-minute search
    Then reloading the related search should keep the exact interval

  Scenario: Inspect exact timestamps at the top of the OTLP time range
    Given acknowledged logs beyond the signed nanosecond range
    When I investigate them in a "full" view with browser languages "en"
    And I load activity for that search with browser languages "en"
    Then I should see the selected service's log messages and exact event times
    And the activity chart should count both logs in the displayed interval

  Scenario: Inspect logs without an original event time
    Given acknowledged logs without an event time, one with an observation time
    When I investigate them in a "full" view with browser languages "en"
    Then the inspector should distinguish observation time from receipt time and show the exact timestamps

  Scenario Outline: See how to recover from an empty or rejected search
    Given acknowledged searchable logs
    When I investigate with "<outcome>" in a "<layout>" view with browser languages "<preferences>"
    Then the "<layout>" view should show "<outcome>" in "<language>" with HTTP <code>

    Examples:
      | outcome            | layout  | preferences | language | code |
      | empty              | full    | en          | en       | 200  |
      | empty              | partial | de          | de       | 200  |
      | broken link        | full    | es          | es       | 400  |
      | broken link        | partial | en          | en       | 400  |
      | dates out of order | partial | de          | de       | 400  |
      | invalid dates      | partial | en          | en       | 400  |
      | wide date range    | partial | en          | en       | 400  |
      | invalid filter     | partial | en          | en       | 400  |

  @duckdb
  Scenario: Storage unavailability is visible and a later query succeeds
    Given acknowledged searchable logs
    When I submit a query while local log storage is unavailable and try again after recovery
    Then the failed query should show that log storage is unavailable in German
    And the later query should show the selected service's log messages and exact event times

  Scenario: A query timeout preserves the selected service outside the catalog
    Given acknowledged searchable logs
    When I retry the Spanish log search without JavaScript after the query deadline expires
    Then the "full" response should show the Spanish log timeout with HTTP 503
    And the recovered log search should keep the selected service and its matching records

  Scenario: An expired in-page log query shows a localized timeout
    Given acknowledged searchable logs
    When my Spanish log query exhausts its budget in the "partial" view
    Then the "partial" response should show the Spanish log timeout with HTTP 503

  @duckdb
  Scenario: An HTTP timeout preserves the log search for a retry
    Given acknowledged searchable logs
    When I retry the Spanish log search without JavaScript after the HTTP deadline expires
    Then the "full" response should show the Spanish log timeout with HTTP 503
    And the recovered log search should keep the selected service and its matching records

  @duckdb
  Scenario: Report an HTTP timeout during an in-page log search
    Given acknowledged searchable logs
    When the HTTP deadline expires during my Spanish log search in the "partial" view
    Then the "partial" response should show the Spanish log timeout with HTTP 503

  @duckdb @prometheus_metrics
  Scenario: A broken pagination link preserves the log filters when the HTTP deadline expires
    Given acknowledged searchable logs
    When I retry the search after a broken log link times out waiting for a query slot
    Then the "full" response should show the Spanish log timeout with HTTP 503
    And the recovered log search should keep the selected service and its matching records

  Scenario: Report localized browser timeouts after the query deadline
    When the query deadline expires while I request these views in Spanish with 216 hours of retention
      | method | path                                                                                                            |
      | GET    | /logs?text=delayed&window=15m                                                                                   |
      | PUT    | /logs                                                                                                           |
      | GET    | /logs?window=15m&service=external&protocol=grpc&instance=a&severity=WARN&text=slow                              |
      | GET    | /logs/activity                                                                                                  |
      | GET    | /metrics?service=web&window=15m                                                                                 |
      | GET    | /metrics?window=15m&service=web&protocol=http&instance=a                                                        |
      | GET    | /metrics?service=einblick&protocol=grpc&window=15m                                                              |
      | PUT    | /metrics?service=web                                                                                            |
      | GET    | /traces?window=15m&service=external&protocol=http&instance=a&operation=slow&min_duration=2ms                    |
      | GET    | /traces?operation=delayed&window=15m                                                                            |
      | GET    | /traces?trace_id=00000000000000000000000000000001&start_time=2020-01-01T00:00:00Z&end_time=2020-01-01T00:15:00Z |
      | PUT    | /traces                                                                                                         |
      | GET    | /traces/activity                                                                                                |
      | PUT    | /traces?trace_id=00000000000000000000000000000001                                                               |
      | GET    | /events?service=web&environment=production&window=15m                                                           |
      | PUT    | /events?service=web&environment=production                                                                      |
    Then each view should show its Spanish timeout with HTTP 503
    And submitting the saved trace form without its trace ID should keep the original time range

  Scenario: Reject malformed saved searches before querying
    When I open these malformed saved searches
      | link                                                                     |
      | /logs?service=web&text=slow&page_size=invalid                            |
      | /metrics?service=web&instance=a&protocol=invalid                         |
      | /traces?service=web&operation=slow&min_duration=invalid&page_size=2      |
      | /traces?service=web&min_duration=2ms&page_size=9999999999999999999999999 |
      | /events?service=web&environment=prod&window=invalid                      |
      | /events?service=web&environment=dev&window=15m&page_size=invalid         |
    Then each malformed search should return HTTP 400

  Scenario: Retry saved searches after a query timeout
    When I open these saved searches during a query timeout and submit their forms after recovery
      | link                                            | expected filters                       |
      | /logs?service=web&text=slow                     | service=web&text=slow                  |
      | /metrics?service=web&instance=a                 | service=web&instance=a                 |
      | /traces?service=web&operation=slow&page_size=2  | service=web&operation=slow&page_size=2 |
      | /traces?service=web&min_duration=2ms            | service=web&min_duration=2ms           |
      | /events?service=web&environment=prod            | service=web&environment=prod&window=1h |
      | /events?service=web&environment=dev&window=15m  | service=web&environment=dev&window=15m |
    Then each retry should succeed with its expected filters

  Scenario Outline: Open each investigation with a complete response
    When I open the initial <view> search for the last 15 minutes
    Then the <view> filters and results should appear together

    Examples:
      | view    |
      | Logs    |
      | Metrics |
      | Traces  |
      | Events  |
