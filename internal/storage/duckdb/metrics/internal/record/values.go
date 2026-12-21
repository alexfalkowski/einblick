// Package record reconstructs OTLP metrics from the DuckDB point columns.
package record

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/otlp"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// Distribution stores only recorded histogram buckets and their explicit bounds.
type Distribution struct {
	// Bounds are the explicit upper limits of the histogram buckets in order.
	Bounds []float64 `json:"bounds"`
	// Counts follow bucket order, with a final entry for observations above the last bound.
	Counts []uint64 `json:"counts"`
}

// Values holds the queryable parts of one numeric or histogram reading.
type Values struct {
	// Distribution holds the JSON bucket data for a recorded histogram. Stale markers keep it in the replay payload.
	Distribution []byte
	// Integer is valid only when the producer supplied an integer reading.
	Integer sql.NullInt64
	// Double is valid only when the producer supplied a floating-point reading.
	Double sql.NullFloat64
	// Count is the total number of observations in the histogram.
	Count uint64
	// Flags distinguish a missing OTLP reading from a recorded zero.
	Flags uint32
}

// Number preserves the OTLP choice between an integer, a double and no value.
func (v *Values) Number() *metrics.NumberDataPoint {
	point := &metrics.NumberDataPoint{Flags: v.Flags}
	if v.Integer.Valid {
		point.Value = &metrics.NumberDataPoint_AsInt{AsInt: v.Integer.Int64}
	} else if v.Double.Valid {
		point.Value = &metrics.NumberDataPoint_AsDouble{AsDouble: v.Double.Float64}
	}
	return point
}

// Reading restores typed attributes when requested for a series or replay.
func (v *Values) Reading(kind string, attributes []byte) (*metrics.NumberDataPoint, *metrics.HistogramDataPoint, error) {
	var list common.KeyValueList
	if len(attributes) > 0 {
		if err := protojson.Unmarshal(attributes, &list); err != nil {
			return nil, nil, err
		}
	}
	if kind == otlp.Histogram {
		point := &metrics.HistogramDataPoint{Flags: v.Flags, Count: v.Count}
		if len(v.Distribution) > 0 {
			var distribution Distribution
			if err := json.Unmarshal(v.Distribution, &distribution); err != nil {
				return nil, nil, err
			}
			point.ExplicitBounds, point.BucketCounts = distribution.Bounds, distribution.Counts
		}
		point.Attributes = list.GetValues()
		return nil, point, nil
	}

	point := v.Number()
	point.Attributes = list.GetValues()
	return point, nil, nil
}

// Restore merges the remaining fields only for replay. A gauge's original
// start is in the payload because its identity always uses zero for start.
func (v *Values) Restore(kind string, start, end uint64, attributes, content []byte) (proto.Message, error) {
	number, histogram, err := v.Reading(kind, attributes)
	if err != nil {
		return nil, err
	}
	var point proto.Message
	if histogram != nil {
		histogram.StartTimeUnixNano, histogram.TimeUnixNano = start, end
		point = histogram
	} else {
		number.StartTimeUnixNano, number.TimeUnixNano = start, end
		point = number
	}
	options := proto.UnmarshalOptions{Merge: true, DiscardUnknown: true}
	return point, options.Unmarshal(content, point)
}
