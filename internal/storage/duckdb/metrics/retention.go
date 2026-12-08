package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Expire removes old records covered by the verified snapshot at path. An empty
// path applies the event-time cutoff alone.
func (r *repository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	cutoffNS := query.UnixNanoseconds(cutoff).String()
	if strings.IsEmpty(path) {
		conn, err := r.db.Conn(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Close()

		return r.expire(ctx, conn, r.statements.MustLookup("queries/expire_points.sql"), cutoffNS)
	}

	var count int64
	err := r.db.ReadCopy(ctx, path, func(conn *sql.Conn, catalog string) error {
		check := r.statements.MustLookup("queries/snapshot_has_points.sql")
		var hasPoints bool
		if err := conn.QueryRowContext(ctx, check, catalog).Scan(&hasPoints); err != nil || !hasPoints {
			return err
		}

		deletePoints := r.statements.MustLookup("queries/expire_captured_points.sql")
		deletePoints = strings.ReplaceAll(deletePoints, "snapshot_db.", catalog+".")

		var err error
		count, err = r.expire(ctx, conn, deletePoints, cutoffNS)
		return err
	})
	return count, err
}

func (r *repository) expire(ctx context.Context, conn *sql.Conn, query, cutoff string) (int64, error) {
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
		for _, path := range []string{"queries/expire_descriptors.sql", "queries/expire_scopes.sql", "queries/expire_resources.sql"} {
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
