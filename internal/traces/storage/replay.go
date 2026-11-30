package storage

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

func (r *repository) matchesStoredSpan(ctx context.Context, batch *exportTx, scope *headerRow, span *trace.Span) (bool, error) {
	find := r.statements.MustLookup("queries/find_span.sql")
	var resourceID, scopeID int64
	var content []byte
	if err := batch.tx.QueryRowContext(ctx, find, span.GetTraceId(), span.GetSpanId()).Scan(&resourceID, &scopeID, &content); err != nil {
		return false, err
	}
	same, err := r.matchesHeader(ctx, batch.tx, &batch.resource, resourceID, "queries/find_resource.sql")
	if err != nil || !same {
		return false, err
	}
	same, err = r.matchesHeader(ctx, batch.tx, scope, scopeID, "queries/find_scope.sql")
	if err != nil || !same {
		return false, err
	}
	current, err := storedFields(span)
	if err != nil {
		return false, err
	}
	return matchesJSON(current, content)
}

func (r *repository) matchesHeader(ctx context.Context, tx *sql.Tx, header *headerRow, id int64, path string) (bool, error) {
	if header.rowID != 0 && id == header.rowID {
		return true, nil
	}
	if same, found := header.matches[id]; found {
		return same, nil
	}
	if header.normalized == nil {
		current, err := storedFields(header.message)
		if err != nil {
			return false, err
		}
		header.normalized = current
		header.matches = make(map[int64]bool)
	}

	var content []byte
	if err := tx.QueryRowContext(ctx, r.statements.MustLookup(path), id).Scan(&content); err != nil {
		return false, err
	}
	same, err := matchesJSON(header.normalized, content)
	if err != nil {
		return false, err
	}
	header.matches[id] = same
	return same, nil
}

// storedFields omits unknown wire fields, which are absent from the stored ProtoJSON.
func storedFields(message proto.Message) (proto.Message, error) {
	content, err := encodeJSON(message)
	if err != nil {
		return nil, err
	}
	current := message.ProtoReflect().New().Interface()
	err = proto.NewJSON().Decode(bytes.NewBufferString(content), current)
	return current, err
}

func matchesJSON(current proto.Message, content []byte) (bool, error) {
	previous := current.ProtoReflect().New().Interface()
	if err := proto.NewJSON().Decode(bytes.NewReader(content), previous); err != nil {
		return false, err
	}
	return proto.Equal(previous, current), nil
}
