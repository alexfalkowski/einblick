package series

import (
	"math"
	"math/big"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/encoding/proto"
	"github.com/alexfalkowski/go-service/v4/time"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// nextStoredPoint advances the query and returns nil at the end of the rows.
func nextStoredPoint(rows *sql.Rows, kind string) (*Point, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}

	var (
		point   Point
		content []byte
	)
	err := rows.Scan(&point.SeriesKey, &point.StartNS, &point.EndNS, &point.Temporality,
		&content, &point.Bucket, &point.Ambiguous, &point.resource, &point.scope)
	if err != nil {
		return nil, err
	}
	return &point, point.decode(content, kind)
}

func (p *Point) decode(content []byte, kind string) error {
	var target proto.Message
	if kind == otlp.Histogram {
		p.Histogram = &metrics.HistogramDataPoint{}
		target = p.Histogram
	} else {
		p.Number = &metrics.NumberDataPoint{}
		target = p.Number
	}

	return proto.NewJSON().Decode(bytes.NewReader(content), target)
}

// Point contains one stored observation and its position in the query window.
type Point struct {
	// Number holds the numeric reading for a gauge or sum.
	Number *metrics.NumberDataPoint

	// Histogram holds the reading for an explicit histogram.
	Histogram *metrics.HistogramDataPoint

	// SeriesKey identifies points with matching source, instrument and attributes.
	SeriesKey string

	// resource is the encoded resource header for a per-series response.
	resource []byte

	// scope is the encoded instrumentation scope header for a per-series response.
	scope []byte

	// StartNS is the stored interval start in Unix nanoseconds, zero for gauges.
	StartNS uint64

	// EndNS is the collection timestamp in Unix nanoseconds.
	EndNS uint64

	// Bucket indexes the output bucket, with a negative value for lookback.
	Bucket int

	// Temporality determines how to calculate increases between observations.
	Temporality metrics.AggregationTemporality

	// Ambiguous marks multiple intervals in the series with the same collection time.
	Ambiguous bool
}

func (p *Point) timeSeries() storage.TimeSeries {
	// The SQL query omits source headers for combined results.
	if len(p.resource) == 0 {
		return storage.TimeSeries{}
	}
	series := storage.TimeSeries{Resource: p.resource, Scope: p.scope}
	if p.Histogram != nil {
		series.Attributes = p.Histogram.GetAttributes()
	} else {
		series.Attributes = p.Number.GetAttributes()
	}
	return series
}

// Recorded reports whether the observation is present, current and unambiguous.
func (p *Point) Recorded() bool {
	return p != nil && !p.Ambiguous && !p.Stale()
}

// Stale reports whether the observation explicitly carries no recorded value.
func (p *Point) Stale() bool {
	flags := p.Number.GetFlags() | p.Histogram.GetFlags()
	return !p.Ambiguous && otlp.NoRecordedValue(flags)
}

// ElapsedNS finds the elapsed time covered by a usable observation.
func (p *Point) ElapsedNS(previous *Point, cutoff uint64) (uint64, bool) {
	if !p.Recorded() || p.StartNS == 0 || p.StartNS >= p.EndNS {
		return 0, false
	}
	if p.SameCumulativeStart(previous) {
		if !previous.Recorded() {
			return 0, false
		}
		return p.EndNS - previous.EndNS, true
	}

	cumulative := p.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
	if (cumulative && p.StartNS < cutoff) || (previous != nil && p.StartNS < previous.EndNS) {
		return 0, false
	}
	return p.EndNS - p.StartNS, true
}

// SameCumulativeStart reports whether the earlier point shares this cumulative start.
func (p *Point) SameCumulativeStart(previous *Point) bool {
	return previous != nil && p.StartNS == previous.StartNS &&
		p.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
}

func (p *Point) hasCounterBaseline(previous *Point) bool {
	if !previous.Recorded() {
		return false
	}
	if p.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA {
		// The host SDK reports the full OS counter in its first asynchronous delta.
		return previous.EndNS == p.StartNS
	}
	return p.SameCumulativeStart(previous)
}

// Increase returns the change in a counter or histogram count.
func (p *Point) Increase(previous *Point) (float64, bool) {
	if p.Histogram != nil {
		current := p.Histogram.GetCount()
		if p.SameCumulativeStart(previous) {
			prior := previous.Histogram.GetCount()
			if current < prior {
				return 0, false
			}
			current -= prior
		}
		return float64(current), true
	}
	if p.SameCumulativeStart(previous) {
		return numericDifference(p.Number, previous.Number)
	}
	value, valid := numericValue(p.Number)
	return value, valid && value >= 0
}

// NumericValue returns the gauge or sum reading when it is finite.
func (p *Point) NumericValue() (float64, bool) {
	return numericValue(p.Number)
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
