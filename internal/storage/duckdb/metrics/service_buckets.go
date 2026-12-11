package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/strings"
)

type responseStatus int

const (
	unknownStatus responseStatus = iota
	otherStatus
	clientError
	failedStatus
	statusCount
)

func newInstrumentGroup(point *servicePoint, window *pointWindow) instrumentGroup {
	if point.histogram != nil {
		return newDistributionGroup(window, point.group == "service")
	}
	calculation := storage.LastValue
	if point.isRate() {
		calculation = storage.Rate
	}
	return instrumentGroup{values: newBucketAggregation(window, calculation)}
}

func newDistributionGroup(window *pointWindow, requests bool) instrumentGroup {
	group := instrumentGroup{distributions: newBucketAggregation(window, storage.Percentiles)}
	for i := range group.distributions.totals {
		group.distributions.totals[i].nonnegative = true
	}
	if requests {
		group.values = newBucketAggregation(window, storage.Rate)
		group.statuses = make([][statusCount]float64, len(window.activity.Buckets))
	}
	return group
}

type instrumentGroup struct {
	// values combine rates or last values across streams.
	values *bucketAggregation
	// distributions pool compatible request histograms before calculating quantiles.
	distributions *bucketAggregation
	// statuses group request rates by recorded response status in each bucket.
	statuses [][statusCount]float64
	// streams counts distinct streams contributing to this group.
	streams int
}

func (g *instrumentGroup) read(rows *sql.Rows, first *servicePoint) (*servicePoint, error) {
	point := first
	for point != nil && point.name == first.name && point.group == first.group &&
		point.instanceKey == first.instanceKey && point.measurement == first.measurement {
		var err error
		point, err = g.addSeries(rows, point)
		if err != nil {
			return nil, err
		}
	}
	return point, nil
}

func (g *instrumentGroup) addSeries(rows *sql.Rows, first *servicePoint) (*servicePoint, error) {
	status := first.responseStatus()
	g.streams++
	if first.elapsedSeconds.Valid {
		return g.addHistogramBuckets(rows, first, status)
	}

	var series, distribution seriesBucket
	var previous *storedPoint
	point := first
	for point != nil && point.seriesKey == first.seriesKey {
		p := &point.storedPoint
		g.addReading(p, previous, &series, &distribution, status)
		previous = p

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}

	if g.values != nil {
		series.addTo(g.values)
	}

	if g.distributions != nil {
		g.addStatus(series, status)
		distribution.addTo(g.distributions)
	}
	return point, nil
}

func (g *instrumentGroup) addReading(point, previous *storedPoint, series, distribution *seriesBucket, status responseStatus) {
	if g.values != nil {
		if point.bucket >= 0 && point.bucket != series.index {
			g.addStatus(*series, status)
		}
		series.addPoint(point, previous, g.values)
	}
	if g.distributions != nil {
		distribution.addPoint(point, previous, g.distributions)
	}
}

func (g *instrumentGroup) addHistogramBuckets(rows *sql.Rows, first *servicePoint, status responseStatus) (*servicePoint, error) {
	point := first
	for point != nil && point.seriesKey == first.seriesKey {
		latency := &g.distributions.totals[point.bucket]
		latency.reportingSeries++

		if point.missingBaseline {
			latency.coverage = latency.coverage.Merge(storage.Unavailable)
		}
		if g.values != nil {
			g.addHistogramRate(point, status)
		}
		if !latency.addHistogram(&point.storedPoint, nil) {
			latency.coverage = latency.coverage.Merge(storage.Unavailable)
		}

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}
	return point, nil
}

func (g *instrumentGroup) addHistogramRate(point *servicePoint, status responseStatus) {
	rate := &g.values.totals[point.bucket]
	rate.reportingSeries++
	if point.missingBaseline {
		rate.coverage = rate.coverage.Merge(storage.Unavailable)
	}
	if point.elapsedSeconds.Float64 > 0 {
		series := seriesBucket{
			index: point.bucket, value: float64(point.histogram.GetCount()),
			duration: point.elapsedSeconds.Float64, coverage: storage.Observed,
		}
		series.addTo(g.values)
		g.addStatus(series, status)
	}
}

func (g *instrumentGroup) addStatus(series seriesBucket, status responseStatus) {
	if g.statuses != nil && series.coverage.HasValue() {
		g.statuses[series.index][status] += series.value / series.duration
	}
}

func (g *instrumentGroup) metricBuckets() []storage.MetricBucket {
	return g.values.buckets(true, g.streams)
}

func (g *instrumentGroup) requestBuckets() []storage.RequestBucket {
	traffic := g.metricBuckets()
	latency := g.distributions.buckets(true, g.streams)
	buckets := make([]storage.RequestBucket, len(traffic))
	for i, rate := range traffic {
		status, coverage := g.statuses[i], rate.Coverage
		if rate.DoubleValue != nil && status[unknownStatus] > 0 {
			if status[otherStatus]+status[clientError]+status[failedStatus] > 0 {
				coverage = storage.Partial
			} else {
				coverage = storage.Unavailable
			}
		}
		buckets[i] = storage.RequestBucket{
			Traffic: rate, Latency: latency[i], ClientErrors: status[clientError], Errors: status[failedStatus], StatusCoverage: coverage,
		}
	}
	return buckets
}

func grpcResponseStatus(code string) responseStatus {
	switch {
	case code == "OK":
		return otherStatus
	case !strings.IsEmpty(code):
		return failedStatus
	default:
		return unknownStatus
	}
}

func redisResponseStatus(status string) responseStatus {
	switch status {
	case "ok", "nil":
		return otherStatus
	case "error":
		return failedStatus
	default:
		return unknownStatus
	}
}

func httpResponseStatus(code int64) responseStatus {
	const lastServerError = 599
	switch {
	case code >= http.StatusContinue && code < http.StatusBadRequest:
		return otherStatus
	case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
		return clientError
	case code >= http.StatusInternalServerError && code <= lastServerError:
		return failedStatus
	default:
		return unknownStatus
	}
}
