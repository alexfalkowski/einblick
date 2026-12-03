-- Pick the winning span before the cursor and load summary fields only for the page.
, matches AS (
    SELECT trace_id,
           max(struct_pack(start_timestamp_ns := start_timestamp_ns, id := id, span_id := span_id)) AS latest
    FROM matching_spans
    GROUP BY trace_id
)
, page AS (
    SELECT latest.id AS id, trace_id, latest.start_timestamp_ns AS start_timestamp_ns,
           trace_id || latest.span_id AS span_identity
    FROM matches
    WHERE (latest.start_timestamp_ns, latest.id) < ($8::UHUGEINT, $9::BIGINT)
    ORDER BY latest.start_timestamp_ns DESC, latest.id DESC
    LIMIT $10
)
SELECT page.id, lower(hex(page.trace_id)), coalesce(resource.service_name, ''), span.operation_name,
       scope.scope_name, span.status_code, page.start_timestamp_ns, span.duration_ns
FROM page
JOIN spans span ON span.span_identity = page.span_identity
JOIN trace_scopes scope ON scope.id = span.scope_id
JOIN trace_resources resource ON resource.id = scope.resource_id
ORDER BY page.start_timestamp_ns DESC, page.id DESC;
