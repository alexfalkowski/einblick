@site @traces
Feature: Investigate a distributed trace in the browser

  Scenario Outline: Read the trace in the browser's language
    Given an acknowledged trace crosses services and UTC midnight
    When I investigate that trace in a "<layout>" view with browser languages "<preferences>"
    Then the "<layout>" trace view should use "<language>" with heading "<heading>"
    And the original span names and event should be displayed as text
    And I should see the span attributes, source, timing and status
    And the waterfall ruler should read "0 ms", "0.5 ms", and "1 ms"

    Examples:
      | layout  | preferences          | language | heading            |
      | full    | fr-FR                | en       | Trace details      |
      | full    | de-AT, en;q=0.5      | de       | Trace-Details      |
      | partial | fr;q=0.7, es-MX      | es       | Detalles de la traza |

  Scenario: Open the whole waterfall from a root span result
    Given an acknowledged trace exceeds the configured search page limit
    When I open its drawer from a one-result search and reopen the trace link
    Then both views should show every span in order within the saved search context
    And the spans should share their source details and related-logs link
    And the saved trace should leave the search results in place
    And its request summary should include both the span lookup and the search

  Scenario: Find related logs when a trace has no retained spans
    When I open the drawer for a trace ID with no retained spans
    Then the empty trace message should explain the search scope and offer related logs for that ID

  @duckdb
  Scenario: Follow startup migration work in one waterfall
    When I restart Einblick and open its startup migration trace
    Then the migration waterfall should show DuckDB queries and their result rows under the migration span

  Scenario Outline: Recognize SQL instrumentation in trace results
    Given an acknowledged trace has instrumentation scope "<scope>"
    When I search for that trace's operation
    Then its result should show a SQL badge for "<scope>"

    Examples:
      | scope                           |
      | github.com/XSAM/otelsql         |
      | github.com/pressly/goose/v3/sql |
      | example.org/orders/sql          |
      | sql                             |

  Scenario: Read a single timeline across interleaved sources
    Given interleaved spans were exported separately from two resources sharing an instrumentation scope
    When I investigate that trace in a "partial" view with browser languages "en"
    Then the waterfall should show all spans in chronological order across sources

  Scenario: Read a waterfall with incomplete or cyclic ancestry
    Given a retained trace has spans with these parents in chronological order
      | span | parent |
      | 1    | 2      |
      | 2    | 3      |
      | 3    | root   |
      | 4    | 8      |
      | 5    | 6      |
      | 6    | 5      |
      | 7    | 5      |
    When I investigate that trace in a "partial" view with browser languages "en"
    Then the waterfall depths should be "2, 1, 0, 0, 1, 1, 2"
    And only span 4 should have a missing-parent label

  Scenario: Reopen a trace after its originating search interval has expired
    Given an acknowledged trace crosses services and UTC midnight
    When I reopen its trace link with an expired search interval
    Then I should see the retained spans over the expired search

  Scenario: Reopen fixed and rolling trace bookmarks after the search limit is reduced
    Given an acknowledged trace crosses services and UTC midnight
    And I bookmarked it from a one-hour trace search
    And I bookmarked the trace ID submitted from a rolling one-hour search
    When I reopen both bookmarks with a 15-minute search limit
    Then each bookmark should show the retained spans, its original interval and the search limit message
    And the rolling bookmark's trace permalink and related logs should keep its displayed interval

  Scenario: Reopen a rolling Traces search
    When I reopen a recent Traces search link
    Then the reapplied Traces range should be the last fifteen minutes

  Scenario: Follow a log to its trace and related logs
    Given an acknowledged log correlates with the distributed trace
    When I follow the log to its trace and back to related logs
    And I open Metrics from the related logs and choose a configured service
    Then the linked trace and logs should keep the original trace and exact range
    And the Metrics service picker and selected dashboard should keep the original interval

  Scenario: Keep the selected service when searching and switching between Logs and Traces
    Given an acknowledged log correlates with the distributed trace
    When I search both pages for "e01-client" and switch views for it and "e01-peer"
    Then both searches should show records from "e01-client"
    And switching from Logs to Traces and back should keep "e01-client" and its exact time range
    And switching from Logs to Traces and back should keep "e01-peer" and its exact time range

  Scenario: Keep the date controls steady on a rolling range
    When I switch views with a rolling range selected
    Then both views should keep the rolling range and its exact applied bounds

  @site_catalog_search
  Scenario: Switch operations from a later page of filtered traces
    Given a worker reports repeated operations alongside other services, instances and protocols
    When I select "POST /orders" in the Operation picker on the next page and then clear it
    Then the picker should offer only these root operations throughout the search
      | POST /orders         |
      | POST /orders/preview |
      | GET /orders          |
      | GET /health          |
    And selecting and clearing the operation should keep the other filters and return to the first page

  Scenario: Compare root trace results with activity
    Given two acknowledged traces have multiple spans matching the operation
    And a third matching root starts in the next activity bucket
    And an acknowledged child span matches that operation without its root
    When I search for the operation with one trace per page
    Then I should see one root span with the activity chart
    And I should see how sampling affects the results and activity
    And Trace activity should count two matching roots in the first bucket and one in the next
    And refreshing should show the same trace page and activity buckets

  Scenario: Filter trace results and activity by an unset root span status
    Given two traces for the same operation have UNSET and ERROR roots
    When I select UNSET for the operation search
    Then I should see the matching unset root span and one trace counted in activity

  Scenario Outline: Search by a human-readable minimum span duration
    Given an acknowledged trace crosses services and UTC midnight
    When I search the operation with minimum duration "<duration>"
    Then the duration filter should be "<duration>" and show <count> matching traces

    Examples:
      | duration   | count |
      | 1.000003ms | 1     |
      | 1000003ns  | 1     |
      | 1.000004ms | 0     |

  Scenario Outline: Share the same trace links for equivalent minimum durations
    Given two acknowledged traces have multiple spans matching the operation
    When I search for the operation with minimum durations "<first>" and "<second>"
    Then both searches should link to the same two traces with minimum duration "<canonical>"

    Examples:
      | first | second | canonical |
      | 1ms   | 0.001s | 1ms       |
      | 0     | 0ns    | 0s        |

  Scenario Outline: Report a localized timeout for a trace lookup
    Given an acknowledged trace crosses services and UTC midnight
    When I submit a trace lookup with an expired query budget in the "<layout>" view
    Then the "<layout>" view should show a Spanish trace timeout with HTTP <status>

    Examples:
      | layout  | status |
      | full    | 503    |
      | partial | 503    |

  Scenario: Retry a trace link from a filtered Logs search after a timeout
    Given an acknowledged log correlates with the distributed trace
    When the log's trace link times out and I submit Search after recovery
    Then the trace lookup should have timed out before the retry
    And the linked trace and logs should keep the original trace and exact range

  Scenario: Edit Custom dates after an ID-only trace lookup times out
    Given an acknowledged trace crosses services and UTC midnight
    When a trace ID lookup times out and I clear the ID and edit both dates after recovery
    Then the trace lookup should have timed out before the retry
    And the trace search should use the edited dates
