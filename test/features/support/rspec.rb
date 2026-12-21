# frozen_string_literal: true

RSpec.configure do |config|
  config.wait_timeout = 3
end

RSpec::Matchers.define :have_active_log_query_limit do |limit|
  match do |samples|
    @active = samples.flat_map do |sample|
      sample.lines.filter_map do |line|
        metric = line.match(/\Aeinblick_db_sql_connection_open\{([^}]*)\}\s+(\d+)/)
        metric[2].to_i if metric && metric[1].split(',').include?('status="inuse"')
      end
    end
    @active.max == limit
  end

  failure_message do
    "expected a peak of #{limit} active SQL connections, observed #{@active}"
  end
end

RSpec::Matchers.define :advance_log_query do |pages, record_count, identity|
  match do |page|
    ids = page.logs.map(&identity)
    previous_ids = pages.flat_map { |previous| previous.logs.map(&identity) }
    token = page.next_page_token
    @reason = if pages.size >= record_count
                "exceeded the #{record_count}-page bound from exported fixture records"
              elsif ids.uniq != ids || ids.intersect?(previous_ids)
                'repeated a record'
              elsif !token.empty? && pages.any? { |previous| previous.next_page_token == token }
                'repeated a continuation token'
              elsif !token.empty? && ids.empty?
                'returned an empty page with a continuation token'
              end
    @reason.nil?
  end

  failure_message do
    "expected log pagination to advance: #{@reason}"
  end
end

RSpec::Matchers.define :have_queried_logs do |requests, records, receipt_windows|
  match do |rows|
    contexts = requests.flat_map do |request|
      request.resource_logs.flat_map do |resource|
        resource_header = resource.class.new(resource: resource.resource, schema_url: resource.schema_url)
        resource.scope_logs.flat_map do |scope|
          scope_header = scope.class.new(scope: scope.scope, schema_url: scope.schema_url)
          scope.log_records.map { |record| [resource_header, scope_header, record] }
        end
      end
    end
    @expected = records.map { |record| contexts.find { |entry| entry.last == record } }
    @actual = rows.map { |row| [row.resource, row.scope, row.record] }
    identities = rows.map { |row| [row.event_time.seconds, row.event_time.nanos, row.id] }
    precision = rows.all? do |row|
      record = row.record
      received = (row.receive_time.seconds * 1_000_000_000) + row.receive_time.nanos
      event = record.time_unix_nano.nonzero? || record.observed_time_unix_nano.nonzero? || received
      actual = (row.event_time.seconds * 1_000_000_000) + row.event_time.nanos
      actual == event && receipt_windows[record]&.cover?(received)
    end
    @actual == @expected && identities == identities.sort.reverse && precision
  end

  failure_message do
    "expected #{@expected.size} complete records in latest-first order with exact event and independent receipt times, got #{@actual}"
  end
end

RSpec::Matchers.define :have_stored_log_export do |request|
  match do |rows|
    @expected = request.resource_logs.flat_map do |resource|
      resource_header = resource.class.new(resource: resource.resource, schema_url: resource.schema_url)
      resource.scope_logs.flat_map do |scope|
        scope_header = scope.class.new(scope: scope.scope, schema_url: scope.schema_url)
        scope.log_records.map { |record| [resource_header, scope_header, record] }
      end
    end
    @actual = rows.map do |resource, scope, record, *_timestamps|
      [Opentelemetry::Proto::Logs::V1::ResourceLogs.decode_json(resource),
       Opentelemetry::Proto::Logs::V1::ScopeLogs.decode_json(scope),
       record]
    end
    @actual == @expected
  end

  failure_message do
    "expected #{@expected.size} complete stored log records, got #{@actual.size}; content differs: #{@actual != @expected}"
  end
end

RSpec::Matchers.define :have_log_times do |start_ns, end_ns|
  match do |row|
    timestamp, observed, received, selected = row.drop(3)
    record = row[2]
    timestamp == record.time_unix_nano && observed == record.observed_time_unix_nano &&
      received.between?(start_ns, end_ns) && selected == (timestamp.nonzero? || observed.nonzero? || received)
  end

  failure_message do
    'expected original unsigned nanoseconds, separate receipt time, and Timestamp/ObservedTimestamp/receipt selection'
  end
end

RSpec::Matchers.define :have_log_storage_growth do |request, before|
  match do |after|
    logs = Opentelemetry::Proto::Logs::V1
    resources = before.fetch('log_resources').to_h.transform_values { |content| logs::ResourceLogs.decode_json(content) }
    scopes = before.fetch('log_scopes').map { |_, parent, content| [resources.fetch(parent), logs::ScopeLogs.decode_json(content)] }
    incoming = log_contexts(request)
    @expected = {
      'logs' => request.resource_logs.flat_map(&:scope_logs).sum { |scope| scope.log_records.size },
      'log_scopes' => (incoming.uniq - scopes).size,
      'log_resources' => (incoming.map(&:first).uniq - resources.values).size
    }
    @actual = before.to_h { |table, rows| [table, after.fetch(table).size - rows.size] }
    @actual == @expected
  end

  def log_contexts(request)
    request.resource_logs.flat_map do |resource|
      parent = resource.class.new(resource: resource.resource, schema_url: resource.schema_url)
      resource.scope_logs.filter_map do |scope|
        [parent, scope.class.new(scope: scope.scope, schema_url: scope.schema_url)] if scope.log_records.any?
      end
    end
  end

  failure_message do
    "expected stored row growth #{@expected}, got #{@actual}; empty containers must not allocate context"
  end
end

RSpec::Matchers.define :exclude_log_payload do |request|
  match do |output|
    attributes = request.resource_logs.first.scope_logs.first.log_records.first.attributes
    marker = attributes.find { |attribute| attribute.key == 'request.id' }.value.string_value
    !marker.empty? && !output.include?(marker)
  end

  failure_message do
    'expected all export output to exclude the unique log payload marker, including component=logs diagnostics'
  end
end

RSpec::Matchers.define :have_log_commit do |request|
  match do |output|
    messages = output.each_line.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
    commits = messages.select { |fields| fields['component'] == 'logs' && fields['msg'] == 'log export committed' }
    next commits.any? unless request

    @expected = request.resource_logs.sum { |resource| resource.scope_logs.sum { |scope| scope.log_records.size } }
    commits.any? { |fields| fields['records'] == @expected }
  end

  failure_message do
    "expected a component=logs committed diagnostic with records=#{@expected}"
  end

  failure_message_when_negated do
    'expected no component=logs committed diagnostic for the rejected export'
  end
end

RSpec::Matchers.define :have_duckdb_metric do |name|
  match do |output|
    output.lines.any? do |line|
      sample = line.match(/\A#{Regexp.escape(name)}\{([^}]*)\}\s/)
      sample && sample[1].split(',').include?('db_system_name="duckdb"')
    end
  end

  failure_message do
    "expected a #{name} sample with db_system_name=duckdb"
  end
end

RSpec::Matchers.define :have_recorded_duckdb_rows_since do |previous|
  match do |output|
    duckdb_rows_count(output) > duckdb_rows_count(previous)
  end

  failure_message do
    'expected the DuckDB row operation count to increase after ordinary queries'
  end

  failure_message_when_negated do
    'expected the DuckDB row operation count to stay the same during the health check'
  end

  def duckdb_rows_count(output)
    output.lines.sum do |line|
      sample = line.match(/\Aeinblick_db_client_operation_duration_seconds_count\{([^}]*)\}\s+(\d+)/)
      next 0 unless sample

      labels = sample[1].split(',')
      next 0 unless labels.include?('db_operation_name="sql.rows"') && labels.include?('db_system_name="duckdb"')

      sample[2].to_i
    end
  end
end

RSpec::Matchers.define :exclude_telemetry_payload do |signal, marker|
  match do |output|
    !output.include?("signal=#{signal}") && (!marker || !output.include?(marker))
  end

  failure_message do
    "expected the server log to omit the #{signal} export payload"
  end
end

RSpec::Matchers.define :have_correlated_log_commit do
  match do |output|
    messages = output.each_line.filter_map { |line| JSON.parse(line) if line.start_with?('{') }
    export = "grpc: #{Einblick::OTLP::SERVICES.fetch('logs').fetch(:path)}"
    commits = messages.filter_map do |fields|
      fields['request_id'] if fields['msg'] == 'log export committed' && !fields['request_id'].to_s.empty?
    end
    requests = messages.filter_map { |fields| fields['request_id'] if fields['msg'] == export }
    commits.intersect?(requests)
  end

  failure_message do
    'expected a log export commit and its gRPC access line to share a request ID on stdout'
  end
end

RSpec::Matchers.define :have_local_diagnostic do |message, request_id|
  match do |output|
    output.each_line.any? do |line|
      next false unless line.start_with?('{')

      fields = JSON.parse(line)
      fields['msg'] == message && fields['request_id'] == request_id
    end
  end

  failure_message do
    "expected #{message.inspect} on stdout for request #{request_id}"
  end
end
