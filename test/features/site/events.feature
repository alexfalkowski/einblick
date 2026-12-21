@site @events
Feature: Browse events in the browser

  Scenario: Find a job by structured attributes across pages
    Given job events with overlapping sources, types, subjects and IDs
    When I search Events by source, type and subject and narrow by ID
    Then only the matching jobs appear with the original filters and receipt time
    And the modified link should be rejected

  Scenario: Page through deployments for one service and environment
    Given these acknowledged deployments
      | seconds | action     | service | environment         | version | producer | id     |
      | -10     | rolledback | web     | production          | 1.0.1   | primary  | latest |
      | -60     | deployed   | web     | production          | 1.0.0   | primary  | first  |
      | -30     | upgraded   | web     | production          | 2.0.0   | primary  | shared |
      | -30     | upgraded   | web     | production          | 3.0.0   | replica  | shared |
      | -30     | upgraded   | web     | production          | 3.1.0   | replica  | other  |
      | -30     | deployed   | web     | production-preview  | 5.0.0   | primary  | stage  |
      | -30     | deployed   | web-api | production          | 6.0.0   | primary  | api    |
      | 10      | deployed   | web     | production          | 7.0.0   | primary  | end    |
    When I open Events from Logs for "web" and search "production" one deployment at a time
    And I inspect a deployment activity bucket and continue the search in place
    And I change the environment in a saved continuation link
    Then Events should show only these deployments once, newest first
      | seconds | action      | version |
      | -10     | Rolled back | 1.0.1   |
      | -30     | Upgraded    | 3.0.0   |
      | -30     | Upgraded    | 3.1.0   |
      | -30     | Upgraded    | 2.0.0   |
      | -60     | Deployed    | 1.0.0   |
    And the modified link should be rejected
    And deployment activity should count 5 matches across pages
    And the selected deployment activity bucket should keep the service and environment

  Scenario Outline: Investigate a deployment across the local retention cutoff
    Given an acknowledged deployment of "<service>" near the local retention cutoff
    When I inspect that deployment from a search across the cutoff and follow its investigation links
    Then the deployment details should show its source, identity and exact timestamps
    And "<views>" should show partial coverage for the event's service and exact search bounds

    Examples:
      | service | views                 |
      | web     | Logs, Traces, Metrics |
      | web-api | Logs, Traces          |

  Scenario: Identify a saved range outside event retention
    When I open an Events range entirely outside local retention
    Then Events should report that the time range has expired

  Scenario Outline: Browse Events in the preferred browser language
    When I open Events with browser languages "<preferences>"
    Then I should see the "<heading>" page with "<activity>" and its "<environment>" filter in "<language>"

    Examples:
      | preferences     | heading    | activity                 | environment | language |
      | de-AT, en;q=0.5 | Ereignisse | Ereignisaktivität        | Umgebung    | de       |
      | es-MX, en;q=0.5 | Eventos    | Actividad de eventos     | Entorno     | es       |
      | fr-CA, it;q=0.8 | Events     | Event activity           | Environment | en       |

  @duckdb
  Scenario: Distinguish a failed deployment search from an empty search
    When I submit the same Events search with and without access to local event storage
    Then Events should distinguish a successful empty search from storage unavailability
