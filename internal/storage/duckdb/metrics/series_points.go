package metrics

import (
	"math"
	"math/big"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/time"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// nextStoredPoint advances the query and returns nil at the end of the rows.
func nextStoredPoint(rows *sql.Rows, kind string) (*storedPoint, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}

	var point storedPoint
	var content []byte
	err := rows.Scan(&point.seriesKey, &point.startNS, &point.endNS, &point.temporality,
		&content, &point.bucket, &point.ambiguous, &point.resource, &point.scope)
	if err != nil {
		return nil, err
	}
	return &point, point.decode(content, kind)
}

func (p *storedPoint) decode(content []byte, kind string) error {
	var target proto.Message
	if kind == otlp.Histogram {
		p.histogram = &metrics.HistogramDataPoint{}
		target = p.histogram
	} else {
		p.number = &metrics.NumberDataPoint{}
		target = p.number
	}

	return proto.NewJSON().Decode(bytes.NewReader(content), target)
}

type storedPoint struct {
	// number holds the numeric reading for a gauge or sum.
	number *metrics.NumberDataPoint

	// histogram holds the reading for an explicit histogram.
	histogram *metrics.HistogramDataPoint

	// seriesKey identifies points with matching source, instrument and attributes.
	seriesKey string

	// resource is the encoded resource header for a per-series response.
	resource []byte

	// scope is the encoded instrumentation scope header for a per-series response.
	scope []byte

	// startNS is the stored interval start in Unix nanoseconds, zero for gauges.
	startNS uint64

	// endNS is the collection timestamp in Unix nanoseconds.
	endNS uint64

	// bucket indexes the output bucket, with a negative value for lookback.
	bucket int

	temporality metrics.AggregationTemporality

	// ambiguous marks multiple intervals in the series with the same collection time.
	ambiguous bool
}

func (p *storedPoint) timeSeries() storage.TimeSeries {
	// The SQL query omits source headers for combined results.
	if len(p.resource) == 0 {
		return storage.TimeSeries{}
	}
	series := storage.TimeSeries{Resource: p.resource, Scope: p.scope}
	if p.histogram != nil {
		series.Attributes = p.histogram.GetAttributes()
	} else {
		series.Attributes = p.number.GetAttributes()
	}
	return series
}

func (p *storedPoint) recorded() bool {
	return p != nil && !p.ambiguous && !p.stale()
}

func (p *storedPoint) stale() bool {
	flags := p.number.GetFlags() | p.histogram.GetFlags()
	return !p.ambiguous && otlp.NoRecordedValue(flags)
}

func (p *storedPoint) elapsedNS(previous *storedPoint, cutoff uint64) (uint64, bool) {
	if !p.recorded() || p.startNS == 0 || p.startNS >= p.endNS {
		return 0, false
	}
	if p.sameCumulativeStart(previous) {
		if !previous.recorded() {
			return 0, false
		}
		return p.endNS - previous.endNS, true
	}

	cumulative := p.temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
	if (cumulative && p.startNS < cutoff) || (previous != nil && p.startNS < previous.endNS) {
		return 0, false
	}
	return p.endNS - p.startNS, true
}

func (p *storedPoint) sameCumulativeStart(previous *storedPoint) bool {
	return previous != nil && p.startNS == previous.startNS &&
		p.temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
}

func (p *storedPoint) hasCounterBaseline(previous *storedPoint) bool {
	if !previous.recorded() {
		return false
	}
	if p.temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA {
		// The host SDK reports the full OS counter in its first asynchronous delta.
		return previous.endNS == p.startNS
	}
	return p.sameCumulativeStart(previous)
}

func (p *storedPoint) count(previous *storedPoint) (float64, bool) {
	if p.histogram != nil {
		current := p.histogram.GetCount()
		if p.sameCumulativeStart(previous) {
			prior := previous.histogram.GetCount()
			if current < prior {
				return 0, false
			}
			current -= prior
		}
		return float64(current), true
	}
	if p.sameCumulativeStart(previous) {
		return numericDifference(p.number, previous.number)
	}
	value, valid := numericValue(p.number)
	return value, valid && value >= 0
}

func numericValue(point *metrics.NumberDataPoint) (float64, bool) {
	switch value := point.GetValue().(type) {
	case *metrics.NumberDataPoint_AsInt:
		return float64(value.AsInt), true
	case *metrics.NumberDataPoint_AsDouble:
		return value.AsDouble, !math.IsNaN(value.AsDouble) && !math.IsInf(value.AsDouble, 0)
	default:
		return 0, false
	}
}

func numericDifference(current, previous *metrics.NumberDataPoint) (float64, bool) {
	value, currentOK := numericValue(current)
	prior, priorOK := numericValue(previous)
	if !currentOK || !priorOK || prior < 0 || value < prior {
		return 0, false
	}

	// Subtract integer counters before converting the difference to floating point.
	currentInt, currentIsInt := current.GetValue().(*metrics.NumberDataPoint_AsInt)
	priorInt, priorIsInt := previous.GetValue().(*metrics.NumberDataPoint_AsInt)
	if currentIsInt && priorIsInt {
		if currentInt.AsInt < priorInt.AsInt {
			return 0, false
		}
		return float64(currentInt.AsInt - priorInt.AsInt), true
	}
	if currentIsInt != priorIsInt {
		// Mixed representations can round to the same float above 2^53.
		var a, b big.Rat
		if currentIsInt {
			a.SetInt64(currentInt.AsInt)
			b.SetFloat64(prior)
		} else {
			a.SetFloat64(value)
			b.SetInt64(priorInt.AsInt)
		}
		difference := a.Sub(&a, &b)
		value, _ := difference.Float64()
		return value, difference.Sign() >= 0
	}
	return value - prior, true
}

func seconds(nanoseconds uint64) float64 {
	return float64(nanoseconds) / float64(time.Second)
}
