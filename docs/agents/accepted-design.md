# Accepted design

This index records owner-accepted design choices, tradeoffs and dependency
limitations for agents working on Einblick. The area files carry the same
weight as [AGENTS.md](../../AGENTS.md).

Before recording a finding, audit entry or proposed change, read the relevant
area files and account for the decision and its scope. Revisit a decision when
the owner asks or new evidence changes the documented impact.

- [Backups](accepted-design/backups.md) covers daily snapshots, startup restore,
  clean cutover, and R2 retention.
- [Component composition](accepted-design/composition.md) covers direct Go
  construction and lifecycle registration.
- [Log queries](accepted-design/log-queries.md) covers the repository admission
  boundary and the deferred response resource policy.
- [Telemetry](accepted-design/telemetry.md) covers the service catalog, charts, self-telemetry and signal handling.
