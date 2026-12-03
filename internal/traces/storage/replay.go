package storage

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/strings"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// replaySpan holds the first valid or retained copy for one span identity.
type replaySpan struct {
	// resource identifies the original resource header.
	resource *headerRow
	// scope identifies the original scope header.
	scope *headerRow
	// decoded is shared by copies whose resource and scope both match.
	decoded *trace.Span
	// content is the original ProtoJSON, decoded on the first header match.
	content string
}

// Read one retained body per identity so a replay does not materialize all stored bodies.
func (r *repository) compareRetained(ctx context.Context, batch *exportTx, group spanGroup) error {
	find := r.statements.MustLookup("queries/span_content.sql")
	var resource, scope headerRow
	original := replaySpan{resource: &resource, scope: &scope}
	row := batch.tx.QueryRowContext(ctx, find, group.identity)
	if err := row.Scan(&resource.rowID, &scope.rowID, &original.content); err != nil {
		return err
	}

	return r.compareCopies(ctx, batch, &original, group.spans)
}

func (r *repository) compareCopies(ctx context.Context, batch *exportTx, original *replaySpan, copies []exportSpan) error {
	for _, incoming := range copies {
		if err := ctx.Err(); err != nil {
			return err
		}

		same, err := r.matchesSpan(ctx, batch.tx, incoming, original)
		if err != nil {
			return err
		}
		if same {
			batch.counts.Replayed++
		} else {
			batch.counts.Conflicting++
		}
	}
	return nil
}

func (r *repository) matchesSpan(ctx context.Context, tx *sql.Tx, incoming exportSpan, original *replaySpan) (bool, error) {
	same, err := r.matchesHeader(ctx, tx, incoming.resource, original.resource, "queries/find_resource.sql")
	if err != nil || !same {
		return false, err
	}

	same, err = r.matchesHeader(ctx, tx, incoming.scope, original.scope, "queries/find_scope.sql")
	if err != nil || !same {
		return false, err
	}

	if original.decoded == nil {
		original.decoded, err = decodeSpan(original.content)
		if err != nil {
			return false, err
		}
	}

	if proto.Equal(incoming.span, original.decoded) {
		return true, nil
	}

	current, err := storedFields(incoming.span)
	if err != nil {
		return false, err
	}
	return proto.Equal(current, original.decoded), nil
}

func (r *repository) matchesHeader(ctx context.Context, tx *sql.Tx, header, original *headerRow, path string) (bool, error) {
	if header == original {
		return true, nil
	}

	if original.message != nil {
		return header.matchesRequestHeader(original)
	}

	if same, found := header.storedMatches[original.rowID]; found {
		return same, nil
	}

	if err := header.normalize(); err != nil {
		return false, err
	}

	var content []byte
	if err := tx.QueryRowContext(ctx, r.statements.MustLookup(path), original.rowID).Scan(&content); err != nil {
		return false, err
	}

	same, err := matchesJSON(header.normalized, content)
	if err != nil {
		return false, err
	}

	if header.storedMatches == nil {
		header.storedMatches = make(map[int64]bool)
	}
	header.storedMatches[original.rowID] = same
	return same, nil
}

func (h *headerRow) matchesRequestHeader(original *headerRow) (bool, error) {
	if same, found := h.requestMatches[original]; found {
		return same, nil
	}
	if err := h.normalize(); err != nil {
		return false, err
	}
	if err := original.normalize(); err != nil {
		return false, err
	}

	same := proto.Equal(h.normalized, original.normalized)
	if h.requestMatches == nil {
		h.requestMatches = make(map[*headerRow]bool)
	}
	h.requestMatches[original] = same
	return same, nil
}

func (h *headerRow) normalize() error {
	if h.normalized != nil {
		return nil
	}

	var err error
	h.normalized, err = storedFields(h.message)
	return err
}

func decodeSpan(content string) (*trace.Span, error) {
	span := &trace.Span{}
	err := proto.NewJSON().Decode(strings.NewReader(content), span)
	return span, err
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
