package ingest

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics/internal/record"
	"github.com/alexfalkowski/go-service/v3/encoding/base64"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/protobuf/proto"
)

// pointValues holds the parallel DuckDB lists for new points only.
type pointValues struct {
	flags                []uint32
	integers, doubles    []any
	counts               []uint64
	distributions        []any
	attributes, contents []string
}

// add consumes the normalized clone after comparing its in-request copies.
// The remaining Protobuf fields are only needed when checking a replay.
func (v *pointValues) add(kind string, point metricPoint) error {
	attributes, err := encodeJSON(&common.KeyValueList{Values: point.GetAttributes()})
	if err != nil {
		return err
	}
	v.attributes = append(v.attributes, attributes)
	v.flags = append(v.flags, point.GetFlags())

	var (
		integer, double any
		count           uint64
		distribution    any
	)
	switch p := point.(type) {
	case *metrics.NumberDataPoint:
		switch value := p.GetValue().(type) {
		case *metrics.NumberDataPoint_AsInt:
			integer = value.AsInt
		case *metrics.NumberDataPoint_AsDouble:
			double = value.AsDouble
		}
		p.Attributes, p.TimeUnixNano, p.Flags, p.Value = nil, 0, 0, nil
		if kind != otlp.Gauge {
			p.StartTimeUnixNano = 0
		}
	case *metrics.HistogramDataPoint:
		count = p.GetCount()
		// A stale marker can carry non-finite bounds. Preserve them in the binary payload.
		if !otlp.NoRecordedValue(p.GetFlags()) {
			data, err := json.Marshal(record.Distribution{Bounds: p.GetExplicitBounds(), Counts: p.GetBucketCounts()})
			if err != nil {
				return err
			}
			distribution = string(data)
			p.ExplicitBounds, p.BucketCounts = nil, nil
		}
		p.Attributes, p.StartTimeUnixNano, p.TimeUnixNano, p.Flags, p.Count = nil, 0, 0, 0, 0
	}
	v.integers, v.doubles = append(v.integers, integer), append(v.doubles, double)
	v.counts = append(v.counts, count)
	v.distributions = append(v.distributions, distribution)

	content, err := proto.Marshal(point)
	if err != nil {
		return err
	}
	v.contents = append(v.contents, base64.Encode(content))
	return nil
}
