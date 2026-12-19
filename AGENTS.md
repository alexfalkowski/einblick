# AGENTS.md

Follow [bin/AGENTS.md](bin/AGENTS.md) for shared skills and conventions.
Use the [product requirements](docs/requirements.md) and the relevant
[accepted design decisions](docs/agents/accepted-design.md) when changing behavior.
Update the requirements when the owner changes a product decision.

## Architecture and ownership

New Einblick-specific limits, thresholds, guards, settings, layers and policies
require an explicit owner decision, including when hardcoded. Validate settings
in the owning configuration using framework validation.

For changes to framework patterns or service wiring, inspect go-service at the
version in [go.mod](go.mod) and the closest service under `~/code`. Use
Bezeichner, Standort or Migrieren for gRPC and Web for MVC. Treat sibling
checkouts as read-only references.

Name storage results, helpers and SQL aliases for the data they hold. Reserve
pagination terms for limits and continuation tokens. For one-to-one slice
transformations, allocate the final length and assign by index. Use `append`
for variable-length results.

Keep Go function parameter lists on one line. When one grows too long, move
work to the type that owns the data or split the operation at a natural boundary.

Compose diagnostics in a `logging.go` decorator at the owning constructor or
module. Each DuckDB signal constructor returns the same decorated repository
for ingestion, queries and expiration. The backup package groups its
publication and restore diagnostics in [telemetry.go](internal/storage/duckdb/backup/telemetry.go).

The owner directs PRs, deployment and cutover. Publishing and enabling clients
require explicit scope. Changes to shared skills are reviewed and validated in
`bin` and adopted through a versioned submodule update.

## DuckDB migrations

The [migration-history adapter](internal/storage/duckdb/migrate/dialect.go) records
application through row presence and `applied_at`. Derive Goose's boolean
results from row presence and preserve its query parameter order, result order
and migration-state semantics. Follow the [schema migration guide](docs/development.md#-schema-migrations)
for changes to released schemas.

## Browser interface

Use the [working MVC site](internal/site) as the visual reference and iterate
there with real data. Keep ideas for future changes in
[Dashboard improvements](docs/improvements.md).
Use the [shared tooltip](internal/site/assets/tooltip/tooltip.js)
for pointer hover and keyboard focus. Tooltip text must add context beyond the
trigger. For chart headings, explain what the chart measures and which patterns
are worth investigating.

Prefer native JavaScript and ES modules. Use braces and multiline bodies for
conditionals and loops. Separate calculations from DOM reads and updates.
Name substantial event handlers and use named options when callbacks would
otherwise be hard to distinguish. Keep view-specific behavior with its view.

## Feature tests

Keep the Ruby/Cucumber/Nonnative lifecycle. Put shared setup, actions, fixtures
and storage inspection in World modules under `test/lib`. Register them in
[feature support](test/features/support/env.rb) and centralize test-library
requires in [test/lib/einblick.rb](test/lib/einblick.rb). Step-definition files
contain steps only. Never dispatch another step from a step definition,
including through `step` or `steps`.

Reuse the existing RSpec matchers. Put custom matchers in `test/features/support`.
Use the [development guide](docs/development.md#-tests-and-checks) to select
the focused scenario or feature group for the change.

## Documentation

Follow the README and documentation layout in `~/code/abgleich`. Focus
configuration guidance on Einblick's additions and pitfalls. Keep verification
notes in review evidence. Files under `test/reports/` are disposable.
