# frozen_string_literal: true

module Einblick
  module Backup
    # Exercises backup recovery after a change to the publication codec.
    module World
      def restore_after_compression_change(compressor)
        with_floci do
          publish_restore_fixture(backup_config_with_compressor(compressor))
          @snapshot_stream_header = @floci.download(@restore_key).byteslice(0, 10)
          start_restored_service
        end
      end

      private

      def backup_config_with_compressor(compressor)
        config = YAML.safe_load_file(backup_config_path)
        config.fetch('backup')['compressor'] = compressor
        write_backup_config('compressor', config)
      end
    end
  end
end
