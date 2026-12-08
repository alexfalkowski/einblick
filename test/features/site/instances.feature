@site @site_catalog_search
Feature: Find reporting instances during an investigation

  Scenario Outline: Switch instances on a filtered search
    Given one worker reports only logs, one reports only spans, and one reports both
    When I select "<worker>" in the <page> instance picker and then clear it
    Then the picker should offer only "<worker>" and "shared" throughout the search
    And selecting and clearing the worker should preserve the other search filters
    And the selected <page> result should come from "<worker>"

    Examples:
      | page | worker   |
      | Logs | log-only |

    @traces
    Examples:
      | page   | worker     |
      | Traces | trace-only |
