# Enable native dependencies for DuckDB (DEP-001).
static := 0

include bin/build/make/help.mak
include bin/build/make/grpc.mak
include bin/build/make/git.mak
include bin/build/make/claude.mak
include bin/build/make/codex.mak

.PHONY: features-storage features-storage-logs features-storage-metrics features-storage-traces features-storage-events features-storage-migrations \
	features-backup features-backup-publication features-backup-restore features-backup-scheduling features-backup-staging features-backup-verification \
	features-queries features-queries-logs features-queries-metrics features-queries-traces \
	features-site features-site-logs-events features-site-metrics-traces \
	features-site-logs features-site-metrics features-site-traces features-service \
	coverage-workspace-stage coverage-workspace-restore

override export partition := $(value partition)

# Run durable telemetry storage and schema migration features.
features-storage:
	@$(MAKE) features tags="@storage"

# Run durable log ingestion features.
features-storage-logs:
	@$(MAKE) features tags="@storage and not (@metrics or @traces or @events or @migration)"

# Run durable metric ingestion features.
features-storage-metrics:
	@$(MAKE) features tags="@storage and @metrics"

# Run durable trace ingestion features.
features-storage-traces:
	@$(MAKE) features tags="@storage and @traces"

# Run deployment event intake and local retention features.
features-storage-events:
	@$(MAKE) features tags="@storage and @events"

# Run local schema migration features.
features-storage-migrations:
	@$(MAKE) features tags="@storage and @migration"

# Run DuckDB snapshot features with Floci.
features-backup:
	@$(MAKE) features tags="@backup"

# Run snapshot publication and backup availability features with Floci.
features-backup-publication:
	@$(MAKE) features tags="@backup and not (@backup_restore or @backup_scheduling or @backup_staging or @backup_verification)"

# Run startup restore features with Floci.
features-backup-restore:
	@$(MAKE) features tags="@backup and @backup_restore"

# Run backup scheduling and clock skew features with Floci.
features-backup-scheduling:
	@$(MAKE) features tags="@backup and @backup_scheduling"

# Run snapshot staging and staged retry features with Floci.
features-backup-staging:
	@$(MAKE) features tags="@backup and @backup_staging"

# Run snapshot verification and object-change features with Floci.
features-backup-verification:
	@$(MAKE) features tags="@backup and @backup_verification"

# Run log, metric, and trace query features.
features-queries:
	@$(MAKE) features tags="@queries"

# Run recent log query features.
features-queries-logs:
	@$(MAKE) features tags="@queries and not (@metrics or @traces)"

# Run metric query features.
features-queries-metrics:
	@$(MAKE) features tags="@queries and @metrics"

# Run trace query features.
features-queries-traces:
	@$(MAKE) features tags="@queries and @traces"

# Run Logs, Metrics, Traces, and Events site features.
features-site:
	@$(MAKE) features tags="@site"

# Run Logs, Events and browser session features.
features-site-logs-events:
	@$(MAKE) features tags="@site and not (@metrics or @traces)"

# Run Metrics and Traces site features.
features-site-metrics-traces:
	@$(MAKE) features tags="@site and (@metrics or @traces)"

# Run Logs site features.
features-site-logs:
	@$(MAKE) features tags="@site and not (@metrics or @traces or @events)"

# Run Metrics site features.
features-site-metrics:
	@$(MAKE) features tags="@site and @metrics"

# Run Traces site features.
features-site-traces:
	@$(MAKE) features tags="@site and @traces"

# Run health and other features outside the four tagged groups.
features-service:
	@$(MAKE) features tags="not (@storage or @backup or @queries or @site)"

# Stage raw coverage profiles in a CircleCI workspace partition (set partition to the feature group).
coverage-workspace-stage:
	@./scripts/coverage-workspace stage "$$partition"

# Restore raw CircleCI coverage profiles to test/reports for merging.
coverage-workspace-restore:
	@./scripts/coverage-workspace restore
