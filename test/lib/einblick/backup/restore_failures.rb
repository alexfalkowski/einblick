# frozen_string_literal: true

module Einblick
  module Backup
    SNAPSHOT_SCHEMA_CHANGES = {
      'the snapshot uses a newer schema' => 'UPDATE goose_db_version SET version = 5 WHERE version = 4',
      'the snapshot omits a prior migration' => 'DELETE FROM goose_db_version WHERE version = 1',
      'the snapshot is missing a log column' => 'ALTER TABLE logs DROP COLUMN message',
      'log payloads use the old JSON type' => "ALTER TABLE logs ALTER COLUMN content TYPE JSON USING '{}'::JSON",
      'a log resource ID has no default' => 'ALTER TABLE log_resources ALTER COLUMN id DROP DEFAULT',
      'a log scope ID has no default' => 'ALTER TABLE log_scopes ALTER COLUMN id DROP DEFAULT',
      'a log record ID has no default' => 'ALTER TABLE logs ALTER COLUMN id DROP DEFAULT',
      'the snapshot lacks a trace column' => 'ALTER TABLE trace_scopes DROP COLUMN scope_name',
      'metric payloads use the old JSON type' => "ALTER TABLE metric_points ALTER COLUMN content TYPE JSON USING '{}'::JSON",
      'the snapshot lacks a metric column' => 'ALTER TABLE metric_points DROP COLUMN distribution',
      'the snapshot lacks an event column' => 'ALTER TABLE events DROP COLUMN content',
      'the migration history is a view' => <<~SQL,
        ALTER TABLE goose_db_version RENAME TO old_history;
        CREATE VIEW goose_db_version AS SELECT id, 4::BIGINT AS version, applied_at FROM old_history
      SQL
      'the snapshot contains a log view' => 'ALTER TABLE logs RENAME TO old_logs; CREATE VIEW logs AS FROM old_logs'
    }.freeze

    # Exercises restore errors and linked database paths on a replacement volume.
    module World
      def restore_with_failure(failure)
        with_floci { attempt_restore { configure_restore_failure(failure) } }
      end

      def start_with_dangling_database_link
        with_floci do
          publish_restore_fixture
          @missing_database_link_target = 'missing.duckdb'
          File.symlink(@missing_database_link_target, @restore_path)
          attempt_restore
          @database_link_after_start = File.readlink(@restore_path) if File.symlink?(@restore_path)
        end
      end

      def reopen_linked_database
        with_floci do
          publish_restore_fixture
          target = File.expand_path('linked.duckdb', BACKUP_WORKSPACE)
          File.binwrite(target, unpack_snapshot(@restore_key))
          File.symlink(target, @restore_path)
          reopen_backup_database
        end
      end

      private

      def reopen_backup_database
        @floci.reject_requests
        offset = File.size('reports/server.log')
        with_server_config(@restore_config) do
          @reopened_response = query_logs
          yield if block_given?
          @reopened_backup_log = File.read('reports/server.log', nil, offset)
        end
      end

      def attempt_restore
        with_stopped_server do
          yield if block_given?
          attempt_server_start(@restore_config)
        end
        @live_file_after_failure = File.exist?(@restore_path)
        @staged_restore_files = Dir.glob("#{@restore_path}.restore")
      end

      def configure_restore_failure(failure)
        case failure
        when 'R2 is unavailable' then @floci.reject_requests
        when 'the restore deadline expires' then expire_restore_deadline
        else
          log_database { |connection| connection.query('CHECKPOINT') }
          @restore_key, = seed_backup(Time.now.utc)
          configure_snapshot_failure(failure)
        end
      end

      def configure_snapshot_failure(failure)
        case failure
        when 'the download is damaged' then @floci.corrupt_verification
        when 'the compressed snapshot is invalid' then publish_invalid_compressed_snapshot
        when 'the marker disagrees with the database' then replace_restore_marker
        when 'the snapshot changes before download'
          @floci.before_download(@restore_key) { @floci.seed(@restore_key, 'replacement snapshot') }
        else publish_changed_schema(SNAPSHOT_SCHEMA_CHANGES.fetch(failure))
        end
      end

      def expire_restore_deadline
        config = YAML.safe_load_file(@restore_config)
        config.fetch('backup')['restore_timeout'] = '1ns'
        @restore_config = write_backup_config('restore', config)
      end

      def replace_restore_marker
        checksum = Digest::SHA256.hexdigest(@floci.download(@restore_key))
        @floci.seed("#{@restore_key}.sha256", "#{checksum}\n\"different-etag\"")
      end

      def publish_changed_schema(sql)
        bytes = modify_snapshot(sql)
        @floci.seed_marker(seed_upload(Time.now.utc, bytes), bytes)
      end

      def publish_invalid_compressed_snapshot
        bytes = 'invalid zstd frame'
        key = seed_upload(Time.now.utc, bytes)
        @floci.seed_marker(key, bytes)
      end

      def modify_snapshot(sql)
        path = File.join(BACKUP_WORKSPACE, 'modified.duckdb')
        File.binwrite(path, unpack_snapshot(@restore_key))
        DuckDB::Database.open(path) do |database|
          database.connect { |connection| connection.query(sql) }
        end
        Zstd.compress(File.binread(path))
      end
    end
  end
end
