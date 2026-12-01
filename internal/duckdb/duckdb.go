package duckdb

import (
	"fmt"
	"strconv"

	"github.com/XSAM/otelsql"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/database/sql/driver"
	sqltelemetry "github.com/alexfalkowski/go-service/v3/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	_ "github.com/duckdb/duckdb-go/v2" // Register DuckDB for the shared SQL opener.
)

// NewDB prepares the live database handle. Call Start after startup restore.
func NewDB(cfg *Config) *DB {
	return &DB{cfg: cfg}
}

// DB owns the live DuckDB pool and its metrics registration.
type DB struct {
	// DB is the SQL pool available after Start. Call Stop to release it.
	*sql.DB

	cfg          *Config
	registration metrics.Registration
}

// Start opens and verifies the live pool and registers its metrics.
func (d *DB) Start(ctx context.Context) error {
	option := sqltelemetry.WithAttributes(attributes.DBSystemNameKey.String("duckdb"))
	// Driver exceptions may include bound telemetry values, including span identities.
	spanOptions := sqltelemetry.WithSpanOptions(sqltelemetry.SpanOptions{
		DisableQuery: true,
		RecordError: func(error) bool {
			return false
		},
		// Trace intake inherits the exclusion so committing spans cannot generate another export.
		SpanFilter: func(ctx context.Context, _ otelsql.Method, _ string, _ []driver.NamedValue) bool {
			return !telemetry.IsRequestExcluded(ctx)
		},
	})
	errorAttributes := otelsql.WithSpanErrorAttributesGetter(sqlErrorAttributes)
	db, err := sqltelemetry.Open("duckdb", dsn(d.cfg, d.cfg.Path, "READ_WRITE"), option, spanOptions, errorAttributes)
	if err != nil {
		return err
	}
	if err := db.PingContext(ctx); err != nil {
		return errors.Join(err, db.Close())
	}
	registration, err := sqltelemetry.RegisterDBStatsMetrics(db, option)
	if err != nil {
		return errors.Join(err, db.Close())
	}

	d.DB = db
	d.registration = registration
	return nil
}

// Stop closes the pool and unregisters its metrics after a successful Start.
func (d *DB) Stop(_ context.Context) error {
	return errors.Join(d.Close(), d.registration.Unregister())
}

// OpenReadOnly opens an existing DuckDB file with the configured engine limits.
// The caller closes the returned pool.
func OpenReadOnly(cfg *Config, path string) (*sql.DB, error) {
	return sql.Open("duckdb", dsn(cfg, path, "READ_ONLY"))
}

func dsn(cfg *Config, path, accessMode string) string {
	settings := url.Values{
		"access_mode":                  {accessMode},
		"memory_limit":                 {cfg.MemoryLimit},
		"threads":                      {strconv.Itoa(cfg.Threads)},
		"autoinstall_known_extensions": {"false"},
		"allow_persistent_secrets":     {"false"},
	}
	if !strings.IsEmpty(cfg.SpillLimit) {
		settings.Set("max_temp_directory_size", cfg.SpillLimit)
	}

	return strings.Concat(path, "?", settings.Encode())
}

func sqlErrorAttributes(err error) []attributes.KeyValue {
	return []attributes.KeyValue{attributes.Key("error.type").String(fmt.Sprintf("%T", err))}
}
