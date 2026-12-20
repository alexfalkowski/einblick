package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/series"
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

func newInstrumentGroup(point *servicePoint, window *queryWindow) instrumentGroup {
	if point.Histogram != nil {
		return newDistributionGroup(window, point.group == "service")
	}
	var calculation storage.Calculation
	if point.isRate() {
		calculation = storage.Rate
	} else {
		calculation = storage.LastValue
	}
	return instrumentGroup{values: series.NewAggregation(window.Window, calculation)}
}

func newDistributionGroup(window *queryWindow, requests bool) instrumentGroup {
	group := instrumentGroup{distributions: series.NewDurationAggregation(window.Window)}
	if requests {
		group.values = series.NewAggregation(window.Window, storage.Rate)
		group.requests = make([]requestBucketTotals, len(window.Periods()))
	}
	return group
}

type instrumentGroup struct {
	// values combine rates or last values across streams.
	values *series.Aggregation
	// distributions pool compatible request histograms before calculating quantiles.
	distributions *series.Aggregation
	// requests holds the status rates and new request streams in each bucket.
	requests []requestBucketTotals
	// streams counts streams expected throughout a non-request group.
	streams int
}

type requestBucketTotals struct {
	statusRates [statusCount]float64
	newStreams  int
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
	if g.requests != nil {
		g.requests[first.firstExpectedBucket].newStreams++
	} else {
		g.streams++
	}
	if first.elapsedSeconds.Valid {
		return g.addHistogramBuckets(rows, first, status)
	}

	var (
		values, distribution series.Bucket
		previous             *series.Point
	)
	point := first
	for point != nil && point.SeriesKey == first.SeriesKey {
		p := &point.Point
		g.addReading(p, previous, &values, &distribution, status)
		previous = p

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}

	if g.values != nil {
		values.AddTo(g.values)
	}

	if g.distributions != nil {
		g.addStatus(&values, status)
		distribution.AddTo(g.distributions)
	}
	return point, nil
}

func (g *instrumentGroup) addReading(point, prior *series.Point, values, histogram *series.Bucket, status responseStatus) {
	if g.values != nil {
		if point.Bucket >= 0 && point.Bucket != values.Index() {
			g.addStatus(values, status)
		}
		values.AddPoint(point, prior, g.values)
	}
	if g.distributions != nil {
		histogram.AddPoint(point, prior, g.distributions)
	}
}

func (g *instrumentGroup) addHistogramBuckets(rows *sql.Rows, first *servicePoint, status responseStatus) (*servicePoint, error) {
	point := first
	for point != nil && point.SeriesKey == first.SeriesKey {
		g.distributions.AddDistribution(&point.Point, point.missingBaseline)
		if g.values != nil {
			rate, observed := g.values.AddHistogramRate(&point.Point, point.elapsedSeconds.Float64, point.missingBaseline)
			if observed {
				g.requests[point.Bucket].statusRates[status] += rate
			}
		}

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}
	return point, nil
}

func (g *instrumentGroup) addStatus(bucket *series.Bucket, status responseStatus) {
	if g.requests != nil {
		if rate, observed := bucket.Rate(); observed {
			g.requests[bucket.Index()].statusRates[status] += rate
		}
	}
}

func (g *instrumentGroup) metricBuckets() []storage.MetricBucket {
	return g.values.Buckets(true, g.streams)
}

func (g *instrumentGroup) requestBuckets() []storage.RequestBucket {
	buckets := make([]storage.RequestBucket, len(g.requests))
	var streams int
	for i, totals := range g.requests {
		streams += totals.newStreams
		rate := g.values.Bucket(i, true, streams)
		latency := g.distributions.Bucket(i, true, streams)
		status, coverage := totals.statusRates, rate.Coverage
		if rate.DoubleValue != nil && status[unknownStatus] > 0 {
			if status[otherStatus]+status[clientError]+status[failedStatus] > 0 {
				coverage = storage.Partial
			} else {
				coverage = storage.Unavailable
			}
		}
		buckets[i] = storage.RequestBucket{
			Traffic: rate, Latency: latency, ClientErrors: status[clientError], Errors: status[failedStatus], StatusCoverage: coverage,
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
