# Enable native dependencies for DuckDB (DEP-001).
static := 0

include bin/build/make/help.mak
include bin/build/make/grpc.mak
include bin/build/make/git.mak
include bin/build/make/claude.mak
include bin/build/make/codex.mak

.PHONY: features-storage features-backup features-backup-publication features-backup-restore \
	features-backup-staging features-backup-verification features-queries features-site features-service \
	coverage-workspace-stage coverage-workspace-restore

override export partition := $(value partition)

# Run durable log storage and schema migration features.
features-storage:
	@$(MAKE) features tags="@storage"

# Run DuckDB snapshot features with Floci.
features-backup:
	@$(MAKE) features tags="@backup"

# Run snapshot publication, scheduling, and backup availability features with Floci.
features-backup-publication:
	@$(MAKE) features tags="@backup and not (@backup_restore or @backup_staging or @backup_verification)"

# Run startup restore features with Floci.
features-backup-restore:
	@$(MAKE) features tags="@backup and @backup_restore"

# Run snapshot staging and staged retry features with Floci.
features-backup-staging:
	@$(MAKE) features tags="@backup and @backup_staging"

# Run snapshot verification and object-change features with Floci.
features-backup-verification:
	@$(MAKE) features tags="@backup and @backup_verification"

# Run recent log query features.
features-queries:
	@$(MAKE) features tags="@queries"

# Run Logs site features.
features-site:
	@$(MAKE) features tags="@site"

# Run health, telemetry receipt, and other features outside the four tagged groups.
features-service:
	@$(MAKE) features tags="not (@storage or @backup or @queries or @site)"

# Stage raw coverage profiles in a CircleCI workspace partition (set partition to the feature group).
coverage-workspace-stage:
	@./scripts/coverage-workspace stage "$$partition"

# Restore raw CircleCI coverage profiles to test/reports for merging.
coverage-workspace-restore:
	@./scripts/coverage-workspace restore
