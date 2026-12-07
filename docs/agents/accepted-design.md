# Accepted design

The area files carry the same weight as [Einblick's AGENTS.md](../../AGENTS.md).
[Shared accepted-design guidance](../../bin/AGENTS.md#downstream-repository-defaults)

- [Backups](accepted-design/backups.md) covers daily snapshots, startup restore,
  clean cutover, and R2 retention.
- [Component composition](accepted-design/composition.md) covers direct Go
  construction and lifecycle registration.
- [Log queries](accepted-design/log-queries.md) covers shared browser controls,
  the repository admission boundary and the deferred response resource policy.
- [Telemetry](accepted-design/telemetry.md) covers the service catalog, charts, self-telemetry and signal handling.
