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

func newInstrumentGroup(name string, window *pointWindow, requests bool) instrumentGroup {
	calculation := storage.LastValue
	if requests || name == storage.GoMemoryAllocationsName {
		calculation = storage.Rate
	}
	group := instrumentGroup{values: newBucketAggregation(window, calculation)}
	if requests {
		group.distributions = newBucketAggregation(window, storage.Percentiles)
		for i := range group.distributions.totals {
			group.distributions.totals[i].nonnegative = true
		}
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
	for point != nil && point.name == first.name && point.instanceKey == first.instanceKey {
		var err error
		point, err = g.addSeries(rows, point)
		if err != nil {
			return nil, err
		}
	}
	return point, nil
}

func (g *instrumentGroup) addSeries(rows *sql.Rows, first *servicePoint) (*servicePoint, error) {
	var series, distribution seriesBucket
	var previous *storedPoint
	status := first.responseStatus()
	g.streams++

	point := first
	for point != nil && point.seriesKey == first.seriesKey {
		p := &point.storedPoint
		if g.statuses != nil && p.bucket >= 0 && p.bucket != series.index {
			g.addStatus(series, status)
		}
		series.addPoint(p, previous, g.values)
		if g.distributions != nil {
			distribution.addPoint(p, previous, g.distributions)
		}
		previous = p

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}

	series.addTo(g.values)

	if g.distributions != nil {
		g.addStatus(series, status)
		distribution.addTo(g.distributions)
	}
	return point, nil
}

func (g *instrumentGroup) addStatus(series seriesBucket, status responseStatus) {
	if series.coverage.HasValue() {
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
