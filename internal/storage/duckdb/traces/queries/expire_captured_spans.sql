DELETE FROM spans
WHERE rowid IN (
    SELECT live.rowid
    FROM spans AS live
    WHERE live.start_timestamp_ns < ?::UBIGINT
      AND EXISTS (
          SELECT 1 FROM snapshot_db.spans AS captured
          WHERE captured.span_identity = live.span_identity
            AND captured.id = live.id
            AND captured.received_timestamp_ns = live.received_timestamp_ns)
    LIMIT ?
);
