-- Find the latest matching span per trace and load details only for the selected traces.
, matches AS (
    SELECT trace_id,
           max(struct_pack(start_timestamp_ns := start_timestamp_ns, id := id, span_id := span_id)) AS latest
    FROM matching_spans
    GROUP BY trace_id
)
, selected_traces AS (
    SELECT latest.id AS id, trace_id, latest.start_timestamp_ns AS start_timestamp_ns,
           trace_id || latest.span_id AS span_identity
    FROM matches
    WHERE (latest.start_timestamp_ns, latest.id) < ($10::UHUGEINT, $11::BIGINT)
    ORDER BY latest.start_timestamp_ns DESC, latest.id DESC
    LIMIT $12
)
, trace_summaries AS (
    SELECT selected_traces.id, lower(hex(selected_traces.trace_id)) AS trace_id, coalesce(resource.service_name, '') AS service_name,
           span.operation_name, scope.scope_name, span.status_code, selected_traces.start_timestamp_ns, span.duration_ns,
           NULL::INTEGER AS bucket_index, 0::BIGINT AS bucket_count
    FROM selected_traces
    JOIN spans span ON span.span_identity = selected_traces.span_identity
    JOIN trace_scopes scope ON scope.id = span.scope_id
    JOIN trace_resources resource ON resource.id = scope.resource_id
)
