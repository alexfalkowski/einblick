package ingest

import (
	"encoding/hex"
	"strconv"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// headerRow holds resource or scope metadata. Its row ID is zero until inserted.
type headerRow struct {
	// message contains the incoming resource or scope and its schema URL.
	message proto.Message
	// normalized contains the fields representable in stored ProtoJSON.
	normalized proto.Message
	// storedMatches records matches (true) and conflicts (false) by retained header row ID.
	storedMatches map[int64]bool
	// requestMatches records matches (true) and conflicts (false) by original header pointer in this export.
	requestMatches map[*headerRow]bool
	// rowID identifies the stored header.
	rowID int64
}

type exportSpan struct {
	// resource carries the resource header for this occurrence.
	resource *headerRow
	// scope belongs to the resource above.
	scope *headerRow
	// span contains this occurrence's OTLP span.
	span *trace.Span
}

type spanGroup struct {
	// identity encodes the concatenated trace ID and span ID for DuckDB's string list parameter.
	identity string
	// spans contains valid occurrences of this identity in request order.
	spans []exportSpan
	// retained reports whether the transaction found this identity in storage.
	retained bool
}

type exportTx struct {
	// tx holds the export's read and write snapshot through commit.
	tx *sql.Tx
	// receivedNS is the shared receipt timestamp for new rows.
	receivedNS int64
	// counts records each occurrence's outcome.
	counts Counts
}

func collectSpans(ctx context.Context, req *v1.ExportTraceServiceRequest, counts *Counts) ([]spanGroup, error) {
	indices := make(map[string]int)
	var groups []spanGroup
	for _, resource := range req.GetResourceSpans() {
		resourceHeader := &headerRow{message: &trace.ResourceSpans{Resource: resource.GetResource(), SchemaUrl: resource.GetSchemaUrl()}}
		for _, scope := range resource.GetScopeSpans() {
			scopeHeader := &headerRow{message: &trace.ScopeSpans{Scope: scope.GetScope(), SchemaUrl: scope.GetSchemaUrl()}}
			for _, span := range scope.GetSpans() {
				if err := ctx.Err(); err != nil {
					return nil, err
				}

				if !areSpanIDsValid(span) {
					counts.InvalidIDs++
					continue
				}
				if !areSpanTimestampsValid(span) {
					counts.InvalidTimestamps++
					continue
				}

				identity := hex.EncodeToString(span.GetTraceId()) + hex.EncodeToString(span.GetSpanId())
				index, exists := indices[identity]
				if !exists {
					index = len(groups)
					indices[identity] = index
					groups = append(groups, spanGroup{identity: identity})
				}
				group := &groups[index]
				group.spans = append(group.spans, exportSpan{resource: resourceHeader, scope: scopeHeader, span: span})
			}
		}
	}
	return groups, nil
}

func (w *Writer) findRetained(ctx context.Context, tx *sql.Tx, groups []spanGroup) error {
	keys := make([]string, len(groups))
	for i, group := range groups {
		keys[i] = group.identity
	}

	find := w.statements.MustLookup("queries/find_spans.sql")
	rows, err := tx.QueryContext(ctx, find, keys)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var ordinal int
		if err := rows.Scan(&ordinal); err != nil {
			return err
		}

		groups[ordinal-1].retained = true
	}
	return rows.Err()
}

func (w *Writer) storeSpans(ctx context.Context, batch *exportTx, groups []spanGroup) error {
	var identities, starts, ends, contents []string
	var scopes []int64
	for _, group := range groups {
		if err := ctx.Err(); err != nil {
			return err
		}

		if group.retained {
			if err := w.compareRetained(ctx, batch, group); err != nil {
				return err
			}

			continue
		}

		content, err := w.prepareSpanContent(ctx, batch, group)
		if err != nil {
			return err
		}
		first := group.spans[0]

		if err := w.storeHeaders(ctx, batch.tx, first); err != nil {
			return err
		}

		identities = append(identities, group.identity)
		scopes = append(scopes, first.scope.rowID)
		// Decimal strings preserve the full unsigned OTLP range through database/sql.
		starts = append(starts, strconv.FormatUint(first.span.GetStartTimeUnixNano(), 10))
		ends = append(ends, strconv.FormatUint(first.span.GetEndTimeUnixNano(), 10))
		contents = append(contents, content)
	}
	if len(contents) == 0 {
		return nil
	}

	insert := w.statements.MustLookup("queries/insert_spans.sql")
	_, err := batch.tx.ExecContext(ctx, insert, identities, scopes, starts, ends, contents, batch.receivedNS)
	if err != nil {
		return err
	}

	batch.counts.Stored = len(contents)
	return nil
}

func (w *Writer) prepareSpanContent(ctx context.Context, batch *exportTx, group spanGroup) (string, error) {
	first := group.spans[0]
	content, err := encodeJSON(first.span)
	if err != nil || len(group.spans) == 1 {
		return content, err
	}

	original := replaySpan{resource: first.resource, scope: first.scope, content: content}
	err = w.compareCopies(ctx, batch, &original, group.spans[1:])
	return content, err
}

func (w *Writer) storeHeaders(ctx context.Context, tx *sql.Tx, first exportSpan) error {
	if first.resource.rowID == 0 {
		id, err := w.insertHeader(ctx, tx, "queries/insert_resource.sql", first.resource.message)
		if err != nil {
			return err
		}

		first.resource.rowID = id
	}
	if first.scope.rowID == 0 {
		id, err := w.insertHeader(ctx, tx, "queries/insert_scope.sql", first.scope.message, first.resource.rowID)
		if err != nil {
			return err
		}

		first.scope.rowID = id
	}
	return nil
}
