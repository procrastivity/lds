# Date: {{date}}
#
# lds: Use this file for executable specifications: behaviors that a
# lds: test tool can verify. Write from the view of the user. Describe
# lds: what happens, not how. Give each scenario one behavior, and keep
# lds: the scenarios independent: they share no state. Replace each
# lds: example scenario below, and remove each "# lds:" line.
#
# Gherkin keywords:
#   Feature: Groups related scenarios
#   Background: Steps run before each scenario
#   Scenario: A single test case
#   Scenario Outline: A parameterized test case
#   Given: Preconditions (setup)
#   When: Actions taken
#   Then: Expected outcomes
#   And/But: Additional steps (takes meaning from previous keyword)

Feature: {{title}}
  # lds: Add the user story in three lines, in this form:
  # lds: "As a <persona>", "I want <goal>" and "So that <benefit>".

  # lds: Add a "# Reference:" comment line with the path of the
  # lds: specification that this feature verifies.

  Background:
    # Steps that run before each scenario
    # lds: Add the preconditions that all scenarios share. Use And for
    # lds: each step after the first. When there are none, remove the
    # lds: Background.
    Given the common precondition

  # ============================================
  # Happy Path Scenarios
  # ============================================

  # lds: Add one scenario for each main success path.
  Scenario: Happy path
    Given the precondition
    When the user does the action
    Then the user sees the outcome

  # ============================================
  # Edge Cases
  # ============================================

  # lds: Add one scenario for each unusual but valid condition.
  Scenario: Edge case
    Given the unusual condition
    When the user does the action
    Then the user sees the outcome

  # ============================================
  # Error Handling
  # ============================================

  # lds: Add one scenario for each error. Add a Then or an And step that
  # lds: tells which error message the user sees.
  Scenario: Error case
    Given the precondition
    When the user does an action that fails
    Then the user sees the error message

  # ============================================
  # Parameterized Scenarios
  # ============================================

  # lds: Add a scenario outline when one behavior applies to many values.
  # lds: Write each value as <name> in the steps, and add one Examples
  # lds: column for each name and one row for each case.
  Scenario Outline: Parameterized case
    Given the precondition
    When the user gives <parameter>
    Then the result is <expected_result>

    Examples:
      | parameter | expected_result |
      | value     | result          |

  # ============================================
  # Integration Scenarios
  # ============================================

  # lds: Add one scenario for each behavior that uses an external system.
  # lds: Keep the @integration tag, so a test run can select these
  # lds: scenarios or skip them.
  @integration
  Scenario: Integration case
    Given the external system is available
    When the user does the action
    Then the user sees the outcome
