package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-sync"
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

	// List returns a bounded latest-first page using event-time/ID keysets.
	// New arrivals behind the cursor can enter later pages; refresh to see those ahead.
	// Invalid input returns ErrInvalidQuery; cancellation/deadline errors remain inspectable.
	List(ctx context.Context, query Query) (*Page, error)

	// ListWithActivity returns the first page and total activity from the same
	// database snapshot and retention cutoff. It rejects continuation tokens.
	ListWithActivity(ctx context.Context, query Query) (*Page, *Activity, error)

	// Activity counts all matching logs across the selected interval in one read.
	Activity(ctx context.Context, query Query) (*Activity, error)

	// Expire removes expired logs covered by the verified copy at path. An empty
	// path removes expired logs without a coverage check, for local-only operation.
	Expire(ctx context.Context, path string) (int64, error)
}

// newRepository provides log persistence and queries over the service-owned database.
// The migrate package initializes the schema before the listeners start.
func newRepository(cfg *Config, db *duckdb.DB, pool *sync.BufferPool, statements statements) Repository {
	return &repository{
		config: cfg, db: db, pool: pool, statements: statements, queries: sync.NewSemaphore(1),
	}
}
