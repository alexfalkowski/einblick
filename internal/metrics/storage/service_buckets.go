package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/strings"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
)

type responseStatus int

const (
	unknownStatus responseStatus = iota
	otherStatus
	clientError
	failedStatus
	statusCount
)

func newInstrumentGroup(name string, periods []query.ActivityBucket, requests bool) instrumentGroup {
	group := instrumentGroup{periods: periods, totals: make([]bucketTotals, len(periods)), calculation: LastValue}
	if requests {
		group.calculation = Rate
		group.distributions = make([]bucketTotals, len(periods))
		for i := range group.distributions {
			group.distributions[i].nonnegative = true
		}
		group.statuses = make([][statusCount]float64, len(periods))
	} else if name == GoMemoryAllocationsName {
		group.calculation = Rate
	}
	return group
}

type instrumentGroup struct {
	// calculation selects the native rate or last-value operation.
	calculation Calculation
	// periods are the time buckets shared by all instruments in this query.
	periods []query.ActivityBucket
	// totals combine the rate or last value across streams.
	totals []bucketTotals
	// distributions pool compatible request histograms before calculating quantiles.
	distributions []bucketTotals
	// statuses group request rates by recorded response status in each bucket.
	statuses [][statusCount]float64
	// streams counts distinct streams contributing to this group.
	streams int
}

func (g *instrumentGroup) read(rows *sql.Rows, first *servicePoint, cutoff uint64) (*servicePoint, error) {
	point := first
	for point != nil && point.name == first.name && point.instanceKey == first.instanceKey {
		var err error
		point, err = g.addSeries(rows, point, cutoff)
		if err != nil {
			return nil, err
		}
	}
	return point, nil
}

func (g *instrumentGroup) addSeries(rows *sql.Rows, first *servicePoint, cutoff uint64) (*servicePoint, error) {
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
		p.markGap(previous, g.calculation, g.periods, g.totals)
		series.addPoint(p, previous, cutoff, g.calculation, g.totals)
		if g.distributions != nil {
			p.markGap(previous, Percentiles, g.periods, g.distributions)
			distribution.addPoint(p, previous, cutoff, Percentiles, g.distributions)
		}
		previous = p

		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}

	series.addTo(&g.totals[series.index], g.calculation)

	if g.distributions != nil {
		g.addStatus(series, status)
		distribution.addTo(&g.distributions[distribution.index], Percentiles)
	}
	return point, nil
}

func (g *instrumentGroup) addStatus(series seriesBucket, status responseStatus) {
	if series.coverage.hasValue() {
		g.statuses[series.index][status] += series.value / series.duration
	}
}

func (g *instrumentGroup) metricBuckets() []MetricBucket {
	return metricBuckets(g.totals, g.periods, MetricQuery{Calculation: g.calculation, Combine: true}, g.streams)
}

func (g *instrumentGroup) requestBuckets() []RequestBucket {
	traffic := g.metricBuckets()
	latency := metricBuckets(g.distributions, g.periods, MetricQuery{Calculation: Percentiles, Combine: true}, g.streams)
	buckets := make([]RequestBucket, len(traffic))
	for i, rate := range traffic {
		status, coverage := g.statuses[i], rate.Coverage
		if rate.DoubleValue != nil && status[unknownStatus] > 0 {
			if status[otherStatus]+status[clientError]+status[failedStatus] > 0 {
				coverage = Partial
			} else {
				coverage = Unavailable
			}
		}
		buckets[i] = RequestBucket{
			Traffic: rate, Latency: latency[i], ClientErrors: status[clientError], Errors: status[failedStatus], StatusCoverage: coverage,
		}
	}
	return buckets
}

func (p *servicePoint) responseStatus() responseStatus {
	outcome := p.outcome
	switch p.name {
	case dbClientOperationDurationName:
		return outcome.sqlStatus()
	case semconv.DBClientConnectionsUseTimeName:
		return redisResponseStatus(outcome.redisStatus)
	case rpcServerCallDurationName, rpcClientCallDurationName:
		return grpcResponseStatus(outcome.rpcCode)
	case semconv.HTTPServerRequestDurationName:
		return httpResponseStatus(outcome.httpCode)
	case semconv.HTTPClientRequestDurationName:
		status := httpResponseStatus(outcome.httpCode)
		if status == clientError || (status == unknownStatus && !strings.IsEmpty(outcome.errorType)) {
			return failedStatus
		}
		return status
	}
	return unknownStatus
}

func (o serviceOutcome) sqlStatus() responseStatus {
	if o.overflow {
		return unknownStatus
	}
	if !strings.IsEmpty(o.errorType) {
		return failedStatus
	}
	return otherStatus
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
