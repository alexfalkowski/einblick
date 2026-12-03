package storage

import (
	"encoding/hex"
	"strconv"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/strings"
)

type pointIdentity struct {
	// stream is hex-encoded because the DuckDB driver supports string lists as parameters.
	stream string

	// start preserves the unsigned OTLP timestamp as a decimal string.
	start string

	// end preserves the unsigned OTLP collection timestamp as a decimal string.
	end string
}

type pointGroup struct {
	// metric supplies the first valid reading's headers if the identity is new.
	metric *metricHeader

	// identity matches the three columns of the metric points primary key.
	identity pointIdentity

	// points contains all valid readings for this identity in request order.
	points []metricPoint
}

// pointKeys binds the identity columns as parallel lists, in the same order.
type pointKeys struct {
	// streams holds hex-encoded stream identities.
	streams []string

	// starts holds decimal interval start timestamps.
	starts []string

	// ends holds decimal collection timestamps.
	ends []string
}

func (k *pointKeys) append(identity pointIdentity) {
	k.streams = append(k.streams, identity.stream)
	k.starts = append(k.starts, identity.start)
	k.ends = append(k.ends, identity.end)
}

func (b *exportTx) collectPoint(metric *metricHeader, startNS uint64, point metricPoint) error {
	point = proto.CloneOf(point)
	attrs := point.GetAttributes()
	normalizePointAttributes(attrs, point.GetExemplars())

	stream, err := metric.seriesKey(attrs)
	if err != nil {
		return err
	}

	identity := pointIdentity{
		stream: hex.EncodeToString(stream),
		start:  strconv.FormatUint(startNS, 10),
		end:    strconv.FormatUint(point.GetTimeUnixNano(), 10),
	}
	index, exists := b.indices[identity]
	if !exists {
		index = len(b.groups)
		b.indices[identity] = index
		b.groups = append(b.groups, pointGroup{metric: metric, identity: identity})
	}
	group := &b.groups[index]
	group.points = append(group.points, point)
	return nil
}

func (b *exportTx) store(ctx context.Context) error {
	tx, err := b.repository.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	b.tx = tx

	retained, err := b.findRetained(ctx)
	if err != nil {
		return err
	}

	if err := b.storeNewPoints(ctx, retained); err != nil {
		return err
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return errors.Prefix("metrics: commit", err)
	}
	return nil
}

func (b *exportTx) findRetained(ctx context.Context) ([]bool, error) {
	keys := pointKeys{
		streams: make([]string, len(b.groups)),
		starts:  make([]string, len(b.groups)),
		ends:    make([]string, len(b.groups)),
	}
	for i, group := range b.groups {
		keys.streams[i] = group.identity.stream
		keys.starts[i] = group.identity.start
		keys.ends[i] = group.identity.end
	}

	find := b.repository.statements.MustLookup("queries/find_points.sql")
	rows, err := b.tx.QueryContext(ctx, find, keys.streams, keys.starts, keys.ends)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	retained := make([]bool, len(b.groups))
	for rows.Next() {
		var ordinal int
		if err := rows.Scan(&ordinal); err != nil {
			return nil, err
		}

		retained[ordinal-1] = true
	}
	return retained, rows.Err()
}

func (b *exportTx) storeNewPoints(ctx context.Context, retained []bool) error {
	var keys pointKeys
	var descriptors []int64
	var contents []string
	for i, group := range b.groups {
		if err := ctx.Err(); err != nil {
			return err
		}

		if retained[i] {
			if err := b.compareRetained(ctx, group); err != nil {
				return err
			}
			continue
		}

		content, err := encodeJSON(group.points[0])
		if err != nil {
			return err
		}

		if err := b.compareCopies(ctx, content, group.points[1:]); err != nil {
			return err
		}
		if err := b.storeHeaders(ctx, group.metric); err != nil {
			return err
		}

		keys.append(group.identity)
		descriptors = append(descriptors, group.metric.id)
		contents = append(contents, content)
	}
	if len(contents) == 0 {
		return nil
	}

	insert := b.repository.statements.MustLookup("queries/insert_points.sql")
	_, err := b.tx.ExecContext(ctx, insert, keys.streams, keys.starts, keys.ends, descriptors, contents, b.receivedNS)
	if err != nil {
		return err
	}

	b.counts.Stored += len(contents)
	return nil
}

// Reading by primary key bounds each driver result to one retained body.
func (b *exportTx) compareRetained(ctx context.Context, group pointGroup) error {
	find := b.repository.statements.MustLookup("queries/point_content.sql")
	key := group.identity
	var content string
	if err := b.tx.QueryRowContext(ctx, find, key.stream, key.start, key.end).Scan(&content); err != nil {
		return err
	}
	return b.compareCopies(ctx, content, group.points)
}

func (b *exportTx) compareCopies(ctx context.Context, content string, copies []metricPoint) error {
	if len(copies) == 0 {
		return nil
	}

	retained := copies[0].ProtoReflect().New().Interface()
	if err := proto.NewJSON().Decode(strings.NewReader(content), retained); err != nil {
		return err
	}
	for _, point := range copies {
		if err := ctx.Err(); err != nil {
			return err
		}
		same, err := sameStoredPoint(retained, point)
		if err != nil {
			return err
		}
		if same {
			b.counts.Replayed++
		} else {
			b.counts.Conflicting++
		}
	}
	return nil
}

func sameStoredPoint(retained, point proto.Message) (bool, error) {
	if proto.Equal(retained, point) {
		return true, nil
	}

	// Ignore unknown wire fields, which are outside the stored ProtoJSON schema.
	codec := proto.NewJSON()
	var encoded bytes.Buffer
	if err := codec.Encode(&encoded, point); err != nil {
		return false, err
	}

	known := point.ProtoReflect().New().Interface()
	if err := codec.Decode(&encoded, known); err != nil {
		return false, err
	}
	return proto.Equal(retained, known), nil
}
