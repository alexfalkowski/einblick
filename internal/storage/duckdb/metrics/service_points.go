package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/duckdb/duckdb-go/v2"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

func nextServicePoint(rows *sql.Rows) (*servicePoint, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}

	var (
		point       servicePoint
		kind        string
		flags       uint32
		intValue    sql.NullInt64
		doubleValue sql.NullFloat64
		count       uint64
		bounds      duckdb.Composite[[]float64]
		counts      duckdb.Composite[[]uint64]
	)
	err := rows.Scan(&point.seriesKey, &point.startNS, &point.endNS, &point.temporality,
		&point.bucket, &point.ambiguous, &point.name, &kind, &point.instanceKey,
		&flags, &intValue, &doubleValue, &count, &bounds, &counts,
		&point.outcome.httpCode, &point.outcome.rpcCode, &point.outcome.redisStatus, &point.outcome.errorType, &point.outcome.overflow,
		&point.mountKey, &point.mountpoint, &point.filesystemMeasurement, &point.elapsedSeconds, &point.missingBaseline)
	if err != nil {
		return nil, err
	}

	if kind == otlp.Histogram {
		point.histogram = &metrics.HistogramDataPoint{Flags: flags, Count: count, ExplicitBounds: bounds.Get(), BucketCounts: counts.Get()}
		return &point, nil
	}

	point.number = &metrics.NumberDataPoint{Flags: flags}
	if intValue.Valid {
		point.number.Value = &metrics.NumberDataPoint_AsInt{AsInt: intValue.Int64}
	} else if doubleValue.Valid {
		point.number.Value = &metrics.NumberDataPoint_AsDouble{AsDouble: doubleValue.Float64}
	}
	return &point, nil
}

type servicePoint struct {
	// name identifies the native instrument.
	name string
	// mountpoint holds the mounted directory on the first row for each mount.
	mountpoint string
	// filesystemMeasurement distinguishes total capacity, free space and used space.
	filesystemMeasurement string
	// outcome holds the status attributes on the first row of a histogram stream.
	outcome serviceOutcome
	storedPoint
	// instanceKey groups observations from the same instance within a panel.
	instanceKey int64
	// mountKey groups observations for a selected mount and is zero for other instruments.
	mountKey int64
	// elapsedSeconds is set for a cumulative histogram summary, which can cover zero seconds.
	elapsedSeconds sql.NullFloat64
	// missingBaseline marks an initial cumulative reading whose start precedes retention.
	missingBaseline bool
}

func (p *servicePoint) isFilesystem() bool {
	return p.mountKey != 0
}

func (p *servicePoint) responseStatus() responseStatus {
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
		if status == clientError || (status == unknownStatus && !strings.IsEmpty(outcome.errorType)) {
			return failedStatus
		}
		return status
	}
	return unknownStatus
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

func (o serviceOutcome) sqlStatus() responseStatus {
	if o.overflow {
		return unknownStatus
	}
	if !strings.IsEmpty(o.errorType) {
		return failedStatus
	}
	return otherStatus
}
