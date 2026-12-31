package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/pool"
	"github.com/alexfalkowski/go-service/v4/database/sql"
)

func (w *queryWindow) readPool(rows *sql.Rows, first *servicePoint, overview *pool.Overview) (*servicePoint, error) {
	if first.instanceKey == 0 {
		overview.MarkOverflow(first.measurement, first.Bucket)
		return nextServicePoint(rows)
	}

	readings := pool.NewReadings()
	point := first
	for point != nil && point.group == first.group && point.instanceKey == first.instanceKey {
		measurement := point.measurement
		var err error
		if measurement.IsPoolWait() {
			point, err = w.readWaitSeries(rows, point, &readings)
		} else {
			group := instrumentGroup{values: pool.NewAggregation(w.Window, measurement)}
			point, err = group.read(rows, point)
			readings.Measurements[measurement] = group.metricBuckets()
		}
		if err != nil {
			return nil, err
		}
	}
	overview.Add(readings)
	return point, nil
}

func (w *queryWindow) readWaitSeries(rows *sql.Rows, first *servicePoint, readings *pool.Readings) (*servicePoint, error) {
	stream := readings.StartWaitSeries(w.Window, first.measurement)
	point := first
	for point != nil && point.seriesKey == first.seriesKey {
		stream.AddPoint(&point.Point, point.collectionNS)
		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}
	stream.Finish()
	return point, nil
}
