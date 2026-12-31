package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/database/sql"
)

type instrumentGroup struct {
	values  *series.Aggregation
	streams int
}

func (g *instrumentGroup) read(rows *sql.Rows, first *servicePoint) (*servicePoint, error) {
	point := first
	for point != nil && point.sameInstrument(first) {
		g.streams++
		key := point.seriesKey
		var (
			bucket   series.Bucket
			previous *series.Point
		)
		for point != nil && point.seriesKey == key {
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
	return g.values.CombinedBuckets(g.streams)
}
