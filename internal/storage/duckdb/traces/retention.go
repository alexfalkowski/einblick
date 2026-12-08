package traces

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Expire removes old records covered by the verified snapshot at path. An empty
// path applies the event-time cutoff alone.
func (r *repository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	if strings.IsEmpty(path) {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Close()

		deleteSpans := r.statements.MustLookup("queries/expire_spans.sql")
		return r.expire(ctx, conn, deleteSpans, cutoff.UnixNano())
	}

	var count int64
	err := r.db.ReadCopy(ctx, path, func(conn *sql.Conn, catalog string) error {
		check := r.statements.MustLookup("queries/snapshot_has_spans.sql")
		var hasSpans bool
		if err := conn.QueryRowContext(ctx, check, catalog).Scan(&hasSpans); err != nil || !hasSpans {
			return err
		}

		deleteSpans := r.statements.MustLookup("queries/expire_captured_spans.sql")
		deleteSpans = strings.ReplaceAll(deleteSpans, "snapshot_db.", catalog+".")

		var err error
		count, err = r.expire(ctx, conn, deleteSpans, cutoff.UnixNano())
		return err
	})

	return count, err
}

func (r *repository) expire(ctx context.Context, conn *sql.Conn, deleteSpans string, cutoff int64) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, deleteSpans, cutoff)
	if err != nil {
		return 0, err
	}

	count, err := result.RowsAffected()
	if err != nil || count == 0 {
		return 0, err
	}

	for _, path := range []string{"queries/expire_scopes.sql", "queries/expire_resources.sql"} {
		if _, err := tx.ExecContext(ctx, r.statements.MustLookup(path)); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return count, nil
}
