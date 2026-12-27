package sql

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Expire deletes records before cutoff in batches, running metadata cleanup in
// the same transaction as each deletion. With a verified snapshot at path it
// uses captured instead of local. Both statements bind cutoff and batch size.
// The count includes only committed records, even if a later batch fails.
func (d *DB) Expire(ctx context.Context, path string, cutoff time.Time, local, captured string, cleanup ...string) (int64, error) {
	cutoffNS := query.UnixNanoseconds(cutoff).String()
	if strings.IsEmpty(path) {
		conn, err := d.Conn(ctx)
		if err != nil {
			return 0, err
		}
		defer conn.Close()

		return d.expireBatches(ctx, conn, local, cutoffNS, cleanup)
	}

	var count int64
	err := d.ReadCopy(ctx, path, func(conn *sql.Conn, catalog string) error {
		statement := strings.ReplaceAll(captured, "snapshot_db.", catalog+".")
		var err error
		count, err = d.expireBatches(ctx, conn, statement, cutoffNS, cleanup)
		return err
	})
	return count, err
}

func (d *DB) expireBatches(ctx context.Context, conn *sql.Conn, statement, cutoff string, cleanup []string) (int64, error) {
	var count int64
	for {
		removed, err := d.expireBatch(ctx, conn, statement, cutoff, cleanup)
		if err != nil {
			return count, err
		}
		count += removed
		if removed < d.expirationBatchSize {
			return count, nil
		}
	}
}

func (d *DB) expireBatch(ctx context.Context, conn *sql.Conn, statement, cutoff string, cleanup []string) (int64, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, statement, cutoff, d.expirationBatchSize)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}

	if count > 0 {
		for _, removeUnused := range cleanup {
			if _, err := tx.ExecContext(ctx, removeUnused); err != nil {
				return 0, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
