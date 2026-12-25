package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/request"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/strings"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/dbconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/httpconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
)

const (
	// redisotel still emits the v1.24.0 connection metric names.
	redisConnectionsUseTimeName = semconv.DBClientConnectionsUseTimeName
)

var (
	httpServerRequestDurationName = httpconv.ServerRequestDuration{}.Name()
	httpClientRequestDurationName = httpconv.ClientRequestDuration{}.Name()
	rpcServerCallDurationName     = rpcconv.ServerCallDuration{}.Name()
	rpcClientCallDurationName     = rpcconv.ClientCallDuration{}.Name()
	dbClientOperationDurationName = dbconv.ClientOperationDuration{}.Name()
)

func (w *queryWindow) readRequests(rows *sql.Rows, first *servicePoint, s *storage.ServiceMetrics) (*servicePoint, error) {
	overview := request.NewOverview(w.Window)
	point := first
	for point != nil && point.sameInstrument(first) {
		key := point.SeriesKey
		stream := overview.StartStream(point.firstExpectedBucket, point.lastExpectedBucket, point.responseStatus())
		for point != nil && point.SeriesKey == key {
			if point.elapsedSeconds.Valid {
				stream.AddSummary(&point.Point, point.elapsedSeconds.Float64, point.missingBaseline)
			} else {
				stream.AddPoint(&point.Point)
			}

			var err error
			point, err = nextServicePoint(rows)
			if err != nil {
				return nil, err
			}
		}
		stream.Finish()
	}

	setRequestBuckets(s, first.name, overview.Buckets())
	return point, nil
}

func (p *servicePoint) responseStatus() request.Outcome {
	outcome := p.outcome
	switch p.name {
	case dbClientOperationDurationName:
		return outcome.sqlStatus()
	case redisConnectionsUseTimeName:
		return redisResponseStatus(outcome.redisStatus)
	case rpcServerCallDurationName, rpcClientCallDurationName:
		return grpcResponseStatus(outcome.rpcCode)
	case httpServerRequestDurationName:
		return httpResponseStatus(outcome.httpCode)
	case httpClientRequestDurationName:
		status := httpResponseStatus(outcome.httpCode)
		if status == request.ClientError || (status == request.Unknown && !strings.IsEmpty(outcome.errorType)) {
			return request.Failure
		}
		return status
	}
	return request.Unknown
}

type serviceOutcome struct {
	// rpcCode is the canonical gRPC response status when reported.
	rpcCode string
	// redisStatus is the client outcome, including ordinary missing keys.
	redisStatus string
	// errorType identifies a reported operation or transport failure.
	errorType string
	// httpCode is the HTTP response status, or zero when absent.
	httpCode int64
	// overflow indicates that the SDK aggregated away the SQL outcome.
	overflow bool
}

func (o serviceOutcome) sqlStatus() request.Outcome {
	if o.overflow {
		return request.Unknown
	}
	if !strings.IsEmpty(o.errorType) {
		return request.Failure
	}
	return request.Success
}

func setRequestBuckets(s *storage.ServiceMetrics, name string, buckets []storage.RequestBucket) {
	switch name {
	case httpServerRequestDurationName:
		s.HTTP = buckets
	case rpcServerCallDurationName:
		s.GRPC = buckets
	case httpClientRequestDurationName:
		s.HTTPClient = buckets
	case rpcClientCallDurationName:
		s.GRPCClient = buckets
	case dbClientOperationDurationName:
		s.SQL.Operations = buckets
	case redisConnectionsUseTimeName:
		s.Redis.Operations = buckets
	}
}

func grpcResponseStatus(code string) request.Outcome {
	switch {
	case code == "OK":
		return request.Success
	case !strings.IsEmpty(code):
		return request.Failure
	default:
		return request.Unknown
	}
}

func redisResponseStatus(status string) request.Outcome {
	switch status {
	case "ok", "nil":
		return request.Success
	case "error":
		return request.Failure
	default:
		return request.Unknown
	}
}

func httpResponseStatus(code int64) request.Outcome {
	const lastServerError = 599
	switch {
	case code >= http.StatusContinue && code < http.StatusBadRequest:
		return request.Success
	case code >= http.StatusBadRequest && code < http.StatusInternalServerError:
		return request.ClientError
	case code >= http.StatusInternalServerError && code <= lastServerError:
		return request.Failure
	default:
		return request.Unknown
	}
}
