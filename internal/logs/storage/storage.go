package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	collector "go.opentelemetry.io/proto/otlp/collector/logs/v1"
)

// ErrInvalidLog identifies protobuf content that cannot be represented by the
// pinned log schema. Transport callers must report a permanent input failure.
var ErrInvalidLog = errors.New("logs: invalid protobuf content")

// Repository provides log persistence and queries over the service-owned database.
type Repository interface {
	// Add atomically persists a complete export and returns the committed record
	// count, or zero and an error on failure. Duplicate exports add new records.
	// Empty exports are successful no-ops; failures never acknowledge stored data.
	Add(ctx context.Context, req *collector.ExportLogsServiceRequest) (int, error)

	// List returns the newest matching records first, ordered by event time and ID.
	// A continuation can include new arrivals behind its cursor. Start a new query for newer records.
	// Invalid input returns query.ErrInvalidQuery; cancellation/deadline errors remain inspectable.
	List(ctx context.Context, query Query) (*LogRecords, error)

	// ListWithActivity returns the initial records and total activity from the same
	// database snapshot and retention cutoff. It rejects continuation tokens.
	ListWithActivity(ctx context.Context, query Query) (*LogRecords, *query.Activity, error)

	// Activity counts all matching logs across the selected interval in one read.
	Activity(ctx context.Context, query Query) (*query.Activity, error)

	// Expire removes expired logs covered by the verified copy at path. An empty
	// path removes expired logs without a coverage check, for local-only operation.
	Expire(ctx context.Context, path string) (int64, error)
}
