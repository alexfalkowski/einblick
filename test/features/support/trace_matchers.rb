# frozen_string_literal: true

RSpec::Matchers.define :have_stored_trace_export do |request, receipt_window|
  match do |rows|
    @expected = request.resource_spans.flat_map do |resource|
      resource_header = resource.class.new(resource: resource.resource, schema_url: resource.schema_url)
      resource.scope_spans.flat_map do |scope|
        scope_header = scope.class.new(scope: scope.scope, schema_url: scope.schema_url)
        scope.spans.map { |span| [resource_header, scope_header, span] }
      end
    end
    @actual = rows.map do |row|
      resource, scope, content, *times = row
      span = Opentelemetry::Proto::Trace::V1::Span.decode_json(content)
      next unless times.first(2) == [span.start_time_unix_nano, span.end_time_unix_nano] && receipt_window.cover?(times.last)

      [Opentelemetry::Proto::Trace::V1::ResourceSpans.decode_json(resource),
       Opentelemetry::Proto::Trace::V1::ScopeSpans.decode_json(scope), span]
    end
    values_match?(match_array(@expected), @actual)
  end

  failure_message do
    "expected #{@expected.size} stored spans with complete context and exact timestamps, got #{@actual.size} rows"
  end
end
