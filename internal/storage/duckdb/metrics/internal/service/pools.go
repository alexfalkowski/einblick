package service

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics/internal/pool"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics/internal/series"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

const nanosecondsPerMillisecond = 1e6

func (w *queryWindow) readPool(rows *sql.Rows, first *servicePoint, overview *pool.Overview) (*servicePoint, error) {
	sqlPool := first.group == "sql_pool"
	if first.instanceKey == 0 {
		overview.MarkOverflow(first.measurement, first.Bucket, sqlPool)
		return nextServicePoint(rows)
	}

	readings := pool.Readings{Measurements: make(map[string][]storage.MetricBucket)}
	point := first
	for point != nil && point.group == first.group && point.instanceKey == first.instanceKey {
		measurement := point.measurement
		var err error
		switch measurement {
		case "waits", "wait_ms", "wait_ns":
			point, err = w.readWaitSeries(rows, point, &readings)
		default:
			group := newInstrumentGroup(point, w)
			point, err = group.read(rows, point)
			readings.Measurements[measurement] = group.metricBuckets()
		}
		if err != nil {
			return nil, err
		}
	}
	overview.Add(readings, sqlPool)
	return point, nil
}

func (w *queryWindow) readWaitSeries(rows *sql.Rows, first *servicePoint, readings *pool.Readings) (*servicePoint, error) {
	rates := series.NewAggregation(w.Window, storage.Rate)
	var bucket series.Bucket
	cutoff := w.CutoffNS()
	var previous *servicePoint
	point := first
	for point != nil && point.SeriesKey == first.SeriesKey {
		var prior *series.Point
		if previous != nil {
			prior = &previous.Point
		}
		bucket.AddPoint(&point.Point, prior, rates)
		if point.Bucket >= 0 {
			var start uint64
			if previous != nil && (point.SameCumulativeStart(prior) || point.StartNS == prior.EndNS) {
				start = previous.collectionNS
			} else {
				start = point.StartNS
			}
			increase, coverage := waitIncrease(point, prior, cutoff)
			readings.AddWait(pool.WaitInterval{
				StartNS: start, EndNS: point.collectionNS, Bucket: point.Bucket,
				Increase: increase, Coverage: coverage, CountsEvents: point.measurement == "waits",
			})
		}
		previous = point
		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}
	bucket.AddTo(rates)
	name := first.measurement
	readings.Measurements[name] = storage.MergeBuckets(readings.Measurements[name], rates.Buckets(true, 1), func(a, b float64) float64 {
		return a + b
	})
	return point, nil
}

func waitIncrease(point *servicePoint, previous *series.Point, cutoff uint64) (float64, storage.Coverage) {
	if point.Stale() {
		return 0, storage.Stale
	}
	_, timed := point.ElapsedNS(previous, cutoff)
	increase, valid := point.Increase(previous)
	if !timed || !valid {
		return 0, storage.Unavailable
	}
	if point.measurement == "wait_ns" {
		increase /= nanosecondsPerMillisecond
	}
	return increase, storage.Observed
}
