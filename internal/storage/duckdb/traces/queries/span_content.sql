SELECT span.trace_id, span.span_id, span.parent_span_id,
       span.operation_name, span.span_kind, span.status_code,
       span.start_timestamp_ns::VARCHAR, span.end_timestamp_ns::VARCHAR, span.content
FROM spans AS span
WHERE span.span_identity = unhex(?);
