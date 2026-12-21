# frozen_string_literal: true

module Einblick
  module Storage
    module DuckDB
      # Opens the disposable DuckDB file and supplies fault fixtures for query scenarios.
      module World
        def log_database(&)
          ::DuckDB::Database.open(Einblick.config.duckdb.path) { |database| database.connect(&) }
        end

        # Stop the service before opening the file in a second process.
        def with_log_database(&)
          Nonnative.stop
          log_database(&)
        ensure
          Nonnative.start
        end

        def inspect_payload_compression
          with_log_database do |connection|
            @log_payloads = stored_string_log_payloads(connection)
            @span_payloads = stored_span_payloads(connection)
            @metric_payloads = stored_metric_payloads(connection)
            fields = %w[logs.message logs.content metric_points.distribution spans.content events.content events.extensions]
            @payload_compression = fields.to_h do |field|
              [field, column_compression(connection, field)]
            end
          end
        end

        def column_compression(connection, field)
          table, column = field.split('.')
          connection.query(<<~SQL, table, column).to_a.flatten
            SELECT DISTINCT compression FROM pragma_storage_info(?)
            WHERE column_name = ? AND segment_type <> 'VALIDITY' AND persistent
          SQL
        end

        # A disposable view creates native scan work without a large on-disk fixture.
        # The continuation excludes its extra rows, so recovery is exercised in the
        # same process, with the same query limits and configured timeout.
        def prepare_native_query_work
          query_logs('page_size' => 1)
          @heavy_query = @query.merge('page_size' => 1, 'page_token' => Einblick::V1::ListLogsResponse.decode_json(@response.body).next_page_token)
          prepare_first_log_page
          fixture = File.read('fixtures/query_work.sql').sub('1795086245123456792', (Logs::World::QUERY_TIME + 3).to_s)
          with_log_database { |connection| connection.query(fixture) }
        end

        # The scenario hook also runs when fixture installation or its restart fails.
        def restore_native_query_work
          with_log_database do |connection|
            source = connection.query("SELECT table_name FROM information_schema.tables WHERE table_schema = 'main' " \
                                      "AND table_name = 'query_source_logs'").to_a
            next if source.empty?

            connection.query('DROP VIEW IF EXISTS logs; ALTER TABLE query_source_logs RENAME TO logs')
          end
        end

        def with_unavailable_log_storage
          with_log_database { |connection| connection.query('ALTER TABLE logs RENAME TO unavailable_logs') }
          yield
        ensure
          with_log_database { |connection| connection.query('ALTER TABLE unavailable_logs RENAME TO logs') }
        end

        def export_with_conflicting_names(records, table, column)
          records.each { |record| record.name = "redaction-fixture-#{@export_marker}" }
          # Limit the unique index to fixture names so existing telemetry can stay in the database.
          with_log_database do |connection|
            connection.query(<<~SQL)
              CREATE UNIQUE INDEX export_name_conflict ON #{table}
                ((CASE WHEN starts_with(#{column}, 'redaction-fixture-') THEN #{column} END))
            SQL
          end
          @response = export_telemetry(@signal, @request.class.encode(@request))
        ensure
          with_log_database { |connection| connection.query('DROP INDEX IF EXISTS export_name_conflict') }
        end
      end
    end
  end
end
