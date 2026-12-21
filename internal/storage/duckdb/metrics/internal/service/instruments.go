package service

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics/internal/series"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

func newInstrumentGroup(point *servicePoint, window *queryWindow) instrumentGroup {
	if point.Histogram != nil {
		return instrumentGroup{values: series.NewDurationAggregation(window.Window)}
	}
	var calculation storage.Calculation
	if point.isRate() {
		calculation = storage.Rate
	} else {
		calculation = storage.LastValue
	}
	return instrumentGroup{values: series.NewAggregation(window.Window, calculation)}
}

type instrumentGroup struct {
	values  *series.Aggregation
	streams int
}

func (g *instrumentGroup) read(rows *sql.Rows, first *servicePoint) (*servicePoint, error) {
	point := first
	for point != nil && point.sameInstrument(first) {
		g.streams++
		key := point.SeriesKey
		var (
			bucket   series.Bucket
			previous *series.Point
		)
		for point != nil && point.SeriesKey == key {
			if point.elapsedSeconds.Valid {
				g.values.AddDistribution(&point.Point, point.missingBaseline)
			} else {
				bucket.AddPoint(&point.Point, previous, g.values)
				previous = &point.Point
			}

			var err error
			point, err = nextServicePoint(rows)
			if err != nil {
				return nil, err
			}
		}
		bucket.AddTo(g.values)
	}
	return point, nil
}

func (g *instrumentGroup) metricBuckets() []storage.MetricBucket {
	return g.values.Buckets(true, g.streams)
}
