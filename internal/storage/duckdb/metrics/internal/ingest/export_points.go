package ingest

import (
	"encoding/hex"
	"strconv"

	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/internal/protojson"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics/internal/record"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/slices"
)

type pointIdentity struct {
	// stream is hex-encoded because the DuckDB driver supports string lists as parameters.
	stream string

	// start preserves the unsigned OTLP timestamp.
	start uint64

	// end preserves the unsigned OTLP collection timestamp.
	end uint64
}

type pointGroup struct {
	// metric supplies the first valid reading's headers if the identity is new.
	metric *metricHeader

	// points contains all valid readings for this identity in request order.
	points []metricPoint

	// identity matches the three columns of the metric points primary key.
	identity pointIdentity
}

// pointKeys binds the identity columns as parallel lists, in the same order.
type pointKeys struct {
	// streams holds hex-encoded stream identities.
	streams []string

	// starts holds unsigned interval start timestamps.
	starts []uint64

	// ends holds unsigned collection timestamps.
	ends []uint64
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
		start:  startNS,
		end:    point.GetTimeUnixNano(),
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
	tx, err := b.writer.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	b.tx = tx

	retained, err := b.findRetained(ctx)
	if err != nil {
		return err
	}

	var lookup *sql.Stmt
	if slices.Contains(retained, true) {
		lookup, err = tx.PrepareContext(ctx, b.writer.statements.MustLookup("queries/point_content.sql"))
		if err != nil {
			return err
		}
		defer lookup.Close()
	}

	if err := b.storeNewPoints(ctx, retained, lookup); err != nil {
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
		starts:  make([]uint64, len(b.groups)),
		ends:    make([]uint64, len(b.groups)),
	}
	for i, group := range b.groups {
		keys.streams[i] = group.identity.stream
		keys.starts[i] = group.identity.start
		keys.ends[i] = group.identity.end
	}

	find := b.writer.statements.MustLookup("queries/find_points.sql")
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

func (b *exportTx) storeNewPoints(ctx context.Context, retained []bool, lookup *sql.Stmt) error {
	var (
		keys    pointKeys
		headers []*metricHeader
		values  pointValues
	)
	for i, group := range b.groups {
		if err := ctx.Err(); err != nil {
			return err
		}

		if retained[i] {
			if err := b.compareRetained(ctx, group, lookup); err != nil {
				return err
			}
			continue
		}

		first := group.points[0]
		if err := b.compareNewCopies(ctx, group.points); err != nil {
			return err
		}
		if err := values.add(group.metric.kind, first); err != nil {
			return err
		}
		keys.append(group.identity)
		headers = append(headers, group.metric)
	}
	if len(headers) == 0 {
		return nil
	}
	descriptors, err := b.storeHeaders(ctx, headers)
	if err != nil {
		return err
	}

	insert := b.writer.statements.MustLookup("queries/insert_points.sql")
	_, err = b.tx.ExecContext(ctx, insert, keys.streams, keys.starts, keys.ends, descriptors,
		values.flags, values.integers, values.doubles, values.counts, values.distributions,
		values.attributes, values.contents, b.receivedNS)
	if err != nil {
		return err
	}

	b.counts.Stored += len(headers)
	return nil
}

func (b *exportTx) compareNewCopies(ctx context.Context, points []metricPoint) error {
	if len(points) == 1 {
		return nil
	}
	original, err := protojson.StoredFields(points[0])
	if err != nil {
		return err
	}
	return b.compareCopies(ctx, original, points[1:])
}

// Reading by primary key bounds each driver result to one retained body.
func (b *exportTx) compareRetained(ctx context.Context, group pointGroup, lookup *sql.Stmt) error {
	key := group.identity
	var (
		values              record.Values
		attributes, content []byte
	)
	row := lookup.QueryRowContext(ctx, key.stream, strconv.FormatUint(key.start, 10), strconv.FormatUint(key.end, 10))
	err := row.Scan(&values.Flags, &values.Integer, &values.Double, &values.Count, &values.Distribution, &attributes, &content)
	if err != nil {
		return err
	}
	retained, err := values.Restore(group.metric.kind, key.start, key.end, attributes, content)
	if err != nil {
		return err
	}
	return b.compareCopies(ctx, retained, group.points)
}

func (b *exportTx) compareCopies(ctx context.Context, retained proto.Message, copies []metricPoint) error {
	for _, point := range copies {
		if err := ctx.Err(); err != nil {
			return err
		}
		same, err := protojson.EqualStored(retained, point)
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
