package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage/internal/otlp"
	"github.com/alexfalkowski/go-service/v3/database/sql"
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
		&point.bucket, &point.ambiguous, &point.name, &kind, &point.instanceKey, &point.instance,
		&flags, &intValue, &doubleValue, &count, &bounds, &counts,
		&point.outcome.httpCode, &point.outcome.rpcCode, &point.outcome.redisStatus, &point.outcome.errorType, &point.outcome.overflow)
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
	// instance holds service.instance.id on the first row of the instrument group.
	instance string
	// outcome holds the status attributes on the first row of a histogram stream.
	outcome serviceOutcome
	// storedPoint carries the projected measurement and interval metadata.
	storedPoint
	// instanceKey groups observations from the same runtime instance.
	instanceKey int64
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
