package duckdb

import (
	"strconv"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/telemetry/attributes"
	"github.com/alexfalkowski/go-service/v3/telemetry/metrics"
	"github.com/alexfalkowski/go-signal/v2"
	_ "github.com/duckdb/duckdb-go/v2" // Register DuckDB for the shared SQL opener.
)

func newDB(lc signal.Lifecycle, cfg *Config) *DB {
	db := &DB{cfg: cfg}
	lc.Append(signal.Hook{
		OnStart: db.open,
		OnStop:  db.close,
	})

	return db
}

// DB owns the live DuckDB pool and its metrics registration.
type DB struct {
	// DB is the SQL pool opened by the startup hook and closed on shutdown.
	*sql.DB

	cfg          *Config
	registration metrics.Registration
}

func (d *DB) open(ctx context.Context) error {
	option := telemetry.WithAttributes(attributes.DBSystemNameKey.String("duckdb"))
	db, err := telemetry.Open("duckdb", dsn(d.cfg, d.cfg.Path, "READ_WRITE"), option)
	if err != nil {
		return err
	}
	if err := db.PingContext(ctx); err != nil {
		return errors.Join(err, db.Close())
	}
	registration, err := telemetry.RegisterDBStatsMetrics(db, option)
	if err != nil {
		return errors.Join(err, db.Close())
	}

	d.DB = db
	d.registration = registration
	return nil
}

func (d *DB) close(_ context.Context) error {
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
