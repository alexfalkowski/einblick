package points

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/bytes"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/encoding/proto"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// nextStoredPoint advances the query and returns nil at the end of the rows.
func nextStoredPoint(rows *sql.Rows, kind string) (*storedPoint, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}

	var (
		point   storedPoint
		content []byte
	)
	err := rows.Scan(&point.seriesKey, &point.StartNS, &point.EndNS, &point.Temporality,
		&content, &point.Bucket, &point.Ambiguous, &point.resource, &point.scope)
	if err != nil {
		return nil, err
	}
	return &point, point.decode(content, kind)
}

func (p *storedPoint) decode(content []byte, kind string) error {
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

type storedPoint struct {
	// seriesKey identifies points with matching source, instrument and attributes.
	seriesKey string

	// resource is the encoded resource header for a per-series response.
	resource []byte

	// scope is the encoded instrumentation scope header for a per-series response.
	scope []byte

	// Point holds the decoded observation used in bucket calculations.
	series.Point
}

func (p *storedPoint) timeSeries() storage.TimeSeries {
	// The SQL query omits source headers for combined results.
	if len(p.resource) == 0 {
		return storage.TimeSeries{}
	}
	result := storage.TimeSeries{Resource: p.resource, Scope: p.scope}
	if p.Histogram != nil {
		result.Attributes = p.Histogram.GetAttributes()
	} else {
		result.Attributes = p.Number.GetAttributes()
	}
	return result
}
