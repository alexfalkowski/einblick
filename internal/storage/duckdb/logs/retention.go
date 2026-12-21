package logs

import (
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Expire removes old records covered by the verified snapshot at path. An empty
// path applies the event-time cutoff alone.
func (r *repository) Expire(ctx context.Context, path string) (int64, error) {
	cutoff := query.UnixNanoseconds(r.config.RetentionStart(time.Now())).String()
	if strings.IsEmpty(path) {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Close()

		query := r.statements.MustLookup("queries/expire_logs.sql")
		return r.expire(ctx, conn, query, cutoff)
	}

	var count int64
	err := r.db.ReadCopy(ctx, path, func(conn *sql.Conn, catalog string) error {
		query := r.statements.MustLookup("queries/expire_captured_logs.sql")
		query = strings.ReplaceAll(query, "snapshot_db.", catalog+".")

		var err error
		count, err = r.expire(ctx, conn, query, cutoff)
		return err
	})
	return count, err
}

func (r *repository) expire(ctx context.Context, conn *sql.Conn, query, cutoff string) (int64, error) {
	r.headers.Lock()
	defer r.headers.Unlock()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, query, cutoff)
	if err != nil {
		return 0, err
	}

	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}

	if count > 0 {
		for _, path := range []string{"queries/expire_log_scopes.sql", "queries/expire_log_resources.sql"} {
			if _, err := tx.ExecContext(ctx, r.statements.MustLookup(path)); err != nil {
				return 0, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
