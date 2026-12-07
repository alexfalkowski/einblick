# AGENTS.md

## Shared guidance

Use [bin/AGENTS.md](bin/AGENTS.md) for shared skills, cross-repository defaults
and the process for working with [Einblick's accepted design](docs/agents/accepted-design.md).

## Architecture and simplicity

Before implementation, inspect the closest service under `~/code` and the
relevant go-service implementation at the version pinned in [go.mod](go.mod).
Bezeichner, Standort and Migrieren are gRPC references. Web is the MVC reference.
Check configuration projections, transport and the dominant test harness as well
as the wiring. [Shared framework guidance](bin/skills/project-workflow/references/downstream-defaults.md#containerized-go-service-defaults)

Review storage result fields, type names and imports together. Name storage
variables, helpers and SQL aliases for their data, such as records, summaries
or instruments. Use pagination terms for limits and continuation tokens.
[Einblick composition](docs/agents/accepted-design/composition.md)

New Einblick-specific limits, thresholds, guards, settings, layers and policies
require an explicit owner decision, including when hardcoded. Put settings
validation in the owning configuration and reuse framework validation.

Review responsibilities and inputs when a function declaration or call wraps.
Derive values where they are used and group inputs that form an existing domain
value. Use `make` with the final length and assign by index for one-to-one slice
transformations. Use `append` for variable-length results. Reserve package-level
errors for reusable sentinels or exported error contracts.
[Shared Go conventions](bin/skills/go-standards/references/conventions.md)

Comment unexported fields directly above their declarations when units,
defaults, valid values or lifecycle need explanation. Follow the shared
[GoDoc](bin/skills/go-standards/references/conventions.md#documentation) and
[protobuf field documentation](bin/skills/api-standards/references/conventions.md) rules.

For new or extracted diagnostics, compose a `logging.go` decorator in the
owning constructor or module. Follow Abgleich's `internal/github/logging.go`
and `internal/github/service.go`.
[Shared reliability guidance](bin/skills/reliability-standards/references/nfr-capture.md#cross-cutting-controls)

## SQL naming

Use the [shared SQL naming conventions](bin/skills/naming-standards/references/conventions.md)
for application-owned schemas. Einblick uses names such as `applied_at` and
`received_timestamp_ns`.

The [DuckDB migration-history adapter](internal/database/migrate/dialect.go)
records application through row presence and `applied_at`. Derive Goose's
required boolean query results from row presence. Preserve its query parameter
and result order and migration-state semantics in the adapter.

Before the first release, refine the bootstrap schema and migration-history
adapter directly. Do not add compatibility migrations, legacy-schema fallbacks
or upgrade documentation for unreleased changes unless the owner requests them.
Keep disposable test databases aligned with the current schema. After release,
preserve applied migrations and use new numbered migrations for schema changes.

## Browser interface

Use the [shared tooltip](internal/site/logs/assets/scripts/tooltip.js) for
pointer hover and keyboard focus. Tooltip text must add context beyond what
the trigger already shows. For chart headings, explain what the chart measures
and which patterns are worth investigating.

## Feature tests

Keep the Ruby/Cucumber/Nonnative lifecycle. Put shared setup, actions, fixture
handling and storage inspection in World modules under `test/lib`, registered with
`World(...)` in [feature support](test/features/support/env.rb). Centralize
test-library dependency requires in [test/lib/einblick.rb](test/lib/einblick.rb).
Step-definition files contain steps only. Never dispatch another step from a
step definition, including through `step` or `steps`.
[Shared Ruby conventions](bin/skills/ruby-standards/references/conventions.md#testing)

Use the existing RSpec matchers and add custom matchers in `test/features/support`.
Preserve scenarios and assertions when refactoring shared setup. In scenarios,
`And` and `But` extend the current Given, When or Then phase. Finish the scenario
in the assertion phase. Limit scenarios to the current feature's contract and
exercise its supported entrypoint for negative cases.
[Shared testing guidance](bin/skills/testing-standards/references/principles.md)

## Documentation

Follow Abgleich's README and documentation layout under `~/code/abgleich`.
Focus configuration guidance on Einblick's additions and pitfalls. Keep agent
verification notes in review evidence. Use relevant emoji prefixes on the title
and section headings of every README.
[Shared documentation standards](bin/skills/doc-standards/references/standards.md) ·
[Shared README guidance](bin/skills/doc-standards/references/readme.md)

## Implementation workflow

Use [docs/requirements.md](docs/requirements.md) as the product contract.
While a feature queue is active, `docs/review-and-plan.md` holds its saved
state, dependencies, acceptance evidence and progress. Remove the plan when
the queue and readiness gates are complete. Keep agent instructions here.

Each step is one bounded feature increment. After its agreed scope is complete,
assign any further feature work its own step.
[Shared durable queue guidance](bin/skills/references/long-running-work.md#existing-durable-feature-queues)

Focus the implementation queue on product features and their repository
validation. The owner handles deployment and service cutover; do not track
those tasks or make them prerequisites for feature work.

Number implementation steps consecutively: `E-01`, `E-02`, `E-03`, and so on.
Use the next whole number for each step, including split or inserted work.
Renumber pending steps in execution order and update their references together.
Never reuse completed step IDs or add letter suffixes.

Each continuation handles exactly one step, then stops:

1. Read the saved state and first remaining row. Resume an in-progress or blocked
   step rather than skipping it. Verify its repository state and prerequisites.
2. Set the status to `in progress`; implement only that step with its relevant
   requirements, validation and documentation.
3. On interruption or validation failure, leave the step in the queue. Record
   remaining work, blockers and any actual commands/results needed to resume
   directly in the Markdown plan. Set `in progress` or `blocked` as appropriate.
4. When its feature gates pass, report the result and actual validation. Keep
   only acceptance or recovery context still needed by remaining work directly
   in the Markdown plan; do not add a completed-feature history.
5. Remove the completed row and its notes, select the next first row, set it to
   `ready`, update the next action and resume notes, then stop. Owner review
   remains the next step's entry condition; do not implement it in the same request.
6. Once the queue and readiness gates are complete, retain final acceptance and
   recovery evidence, delete the plan and update incoming links. Keep the product
   specification.

Work serially through the phases, one step and writable repository at a time.
Distinguish proposals from agreed choices and update affected requirements when
choices change. Only material decisions needed by the selected step block it.
Read-only references do not authorize sibling edits. Publishing, deployment and
client enablement require explicit scope; dependency completion does not
activate a consumer. Follow the active runtime's delegation rules.

For UI work, preserve the initial design reference and iterate in the working
MVC service with real data. Do not create another prototype server.

## Validation

Find service checks in the [README](README.md), `make help` and
[CircleCI configuration](.circleci/config.yml). For documentation changes, run
from this repository root:

```sh
python3 tools/check_handoff.py
```

This checks local Markdown targets, requirement/acceptance references and
embedded preview assets/license. It does not validate backend or browser
behavior. Links into uninitialized submodules are reported as skipped.

## Handoff and feedback

Keep required continuation context in `docs/review-and-plan.md`. The
`test/reports/` directory is disposable.

The owner drives refinement and the PR stage. When reviewing feedback, compare
requirements with the available changes and review evidence. Distinguish owner
decisions, patch errors, missing instructions and environment limits.

Propose only the smallest supported change to an existing owning bin skill;
keep service-specific policy here. Skill changes require independent review and
validation in bin. Adoption requires a reviewed/versioned change and the next
feature's actual consumed revision. Feedback review does not authorize skill
edits, publishing, deployment or external messages.
