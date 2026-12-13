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

RSpec::Matchers.define :have_queried_trace_context do |request|
  match do |response|
    resources = request.resource_spans.group_by { |batch| [ordered_context(batch.resource), batch.schema_url] }
    expected = resources.map do |(resource, schema_url), batches|
      have_attributes(resource: satisfy { |actual| ordered_context(actual) == resource }, schema_url:,
                      scopes: match_array(expected_scopes(batches)))
    end
    @span_counts = response.resources.map { |resource| resource.scopes.map { |scope| scope.spans.size } }
    values_match?(match_array(expected), response.resources.to_a)
  end

  failure_message { "expected matching resource and scope context with ordered spans, got span counts #{@span_counts.inspect}" }

  def expected_scopes(batches)
    scopes = batches.flat_map { |batch| batch.scope_spans.to_a }
    scopes.group_by { |batch| [ordered_context(batch.scope), batch.schema_url] }.map do |(scope, schema_url), groups|
      have_attributes(scope: satisfy { |actual| ordered_context(actual) == scope }, schema_url:, spans: match(ordered_spans(groups)))
    end
  end

  def ordered_context(context)
    return unless context

    Google::Protobuf.deep_copy(context).tap { |copy| copy.attributes.replace(copy.attributes.sort_by(&:key)) }
  end

  def ordered_spans(groups)
    records = groups.flat_map { |group| group.spans.to_a }.sort_by(&:start_time_unix_nano)
    records.map { |record| have_attributes(record:) }
  end
end
