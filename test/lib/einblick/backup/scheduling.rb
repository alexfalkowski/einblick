# frozen_string_literal: true

module Einblick
  module Backup
    # Observes staged recovery and the next scheduled capture in the same service run.
    module World
      def configure_backup_retry_delay(seconds)
        config = YAML.safe_load_file(backup_config_path)
        config.fetch('backup')['retry_delay'] = "#{seconds}s"
        @backup_config_path = write_backup_config('scheduling', config)
        @backup_retry_seconds = seconds
      end

      def recover_overdue_snapshot
        with_floci do
          interrupt_staged_upload
          observe_staged_listings
          stamp = -> { date_staged_snapshot(-2 * 86_400) }
          run_snapshot(message: 'DuckDB backup failed', before_start: stamp) do |offset|
            @floci.restore
            wait_for_backup_log(offset, 'DuckDB backup verified')
            inspect_scheduled_capture(offset)
          end
        end
      end

      def recover_future_staged_snapshot(seconds)
        with_verified_future_snapshot(seconds) do |offset, started|
          inspect_scheduled_capture(offset)
          @fresh_capture_window = started..Time.now
          timestamp = File.basename(@snapshot_key).split('-').first
          @fresh_capture_time = Time.strptime(timestamp, '%Y%m%dT%H%M%S.%N%z')
        end
      end

      def observe_failed_followup_listing
        reject_listing = -> { @floci.reject_listing }
        with_verified_future_snapshot(2 * 86_400, on_followup: reject_listing) do |offset|
          observe_followup_failure(offset, '(503)')
        end
      end

      def observe_failed_followup_capture(state)
        change_staging = lambda do
          change_remote_snapshot(state)
          replace_staging
        end
        with_verified_future_snapshot(2 * 86_400, on_followup: change_staging) do |offset|
          observe_followup_failure(offset, 'snapshot staging directory changed since startup')
        end
      end

      def retry_fresh_upload_with_unreadable_marker
        with_verified_future_snapshot(2 * 86_400, on_followup: -> { @floci.reject_upload }) do |offset|
          observe_followup_failure(offset, '(503)')
          @rejected_upload = @floci.rejected_key
          @floci.restore
          @floci.reject_request("#{@staged_snapshot_key}.sha256")
          inspect_scheduled_capture(offset)
        end
      end

      private

      def observe_followup_failure(offset, error)
        wait_for_backup_log(offset, 'DuckDB backup failed')
        @followup_failure = local_backup_diagnostics('DuckDB backup failed').first
        expect(@followup_failure).to include('error' => a_string_including(error))
      end

      def snapshot_key(captured, checksum, suffix = '.duckdb.zstd')
        "snapshots/v1/#{captured.strftime('%Y%m%dT%H%M%S.%9NZ')}-#{checksum}#{suffix}"
      end

      def with_verified_future_snapshot(seconds, previous_capture: nil, on_followup: nil)
        with_floci do
          interrupt_staged_upload
          @floci.restore
          observe_staged_listings(&on_followup)
          started = Time.now
          run_snapshot(before_start: -> { date_staged_snapshot(seconds, previous_capture) }) do |offset|
            @staged_verification_log = @backup_log
            yield offset, started
          end
        end
      end

      def interrupt_staged_upload
        @floci.reject_upload
        run_snapshot(message: 'DuckDB backup failed')
      end

      def date_staged_snapshot(seconds, previous_capture = nil)
        seed_backup(previous_capture) if previous_capture
        directory = staging_directory
        path = Dir.glob(File.join(directory, '*.duckdb.zstd')).fetch(0)
        checksum = Digest::SHA256.file(path).hexdigest
        @staged_capture_time = Time.now.utc.floor + seconds
        @staged_snapshot_key = snapshot_key(@staged_capture_time, checksum)
        File.rename(path, File.join(directory, File.basename(@staged_snapshot_key)))
      end

      def observe_staged_listings(&on_followup)
        @floci.listing_observer = lambda do |requested_at|
          next if @resumed_snapshot_keys

          keys = @floci.keys
          if @staged_discovery_at
            @resumed_snapshot_keys = keys
            on_followup&.call
          elsif keys.include?("#{@staged_snapshot_key}.sha256")
            @staged_discovery_at = requested_at
          end
        end
      end

      def inspect_scheduled_capture(offset)
        wait_for_backup_log(offset, 'DuckDB backup verified', scheduled_delay: @backup_retry_seconds.to_i, occurrences: 2)
        inspect_snapshot(@floci.keys - @resumed_snapshot_keys)
      end
    end
  end
end
