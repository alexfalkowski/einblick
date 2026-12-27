package sql

import (
	"embed"
	"fmt"
	"strconv"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-signal/v2"
	_ "github.com/duckdb/duckdb-go/v2" // Register DuckDB for the shared SQL opener.
)

//go:embed queries
var queries embed.FS

// Open opens the live DuckDB pool and registers startup verification and cleanup.
// Run startup restore before calling Open.
func Open(lc signal.Lifecycle, cfg *Config) (*DB, error) {
	statements, err := LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}

	option := telemetry.WithAttributes(attributes.DBSystemNameKey.String("duckdb"))
	// Einblick records SQL text and driver exceptions to diagnose local database failures.
	// We accept that these spans can contain local paths and bound telemetry values.
	errorAttributes := telemetry.WithSpanErrorAttributesGetter(errorAttributes)

	db, err := telemetry.Open("duckdb", dsn(cfg, cfg.Path, "READ_WRITE"), option, errorAttributes)
	if err != nil {
		return nil, err
	}

	registration, err := telemetry.RegisterDBStatsMetrics(db, option)
	if err != nil {
		return nil, errors.Join(err, db.Close())
	}

	live := &DB{DB: db, registration: registration, statements: statements, expirationBatchSize: cfg.GetExpirationBatchSize()}
	lc.Append(signal.Hook{
		OnStart: func(ctx context.Context) error {
			if err := db.PingContext(ctx); err != nil {
				return errors.Join(err, errors.Join(db.Close(), registration.Unregister()))
			}
			return nil
		},
		OnStop: func(context.Context) error {
			return errors.Join(db.Close(), registration.Unregister())
		},
	})
	return live, nil
}

// DB owns the live DuckDB pool and its metrics registration.
type DB struct {
	// DB is the open SQL pool.
	*sql.DB

	registration        metrics.Registration
	statements          Statements
	expirationBatchSize int64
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

func errorAttributes(err error) []attributes.KeyValue {
	return []attributes.KeyValue{attributes.Key("error.type").String(fmt.Sprintf("%T", err))}
}
