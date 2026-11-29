package storage

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Expire(ctx context.Context, path string) (int64, error) {
	cutoff := unixNanoseconds(r.config.RetentionStart(time.Now())).String()
	if strings.IsEmpty(path) {
		query := r.statements.MustLookup("queries/expire_logs.sql")
		return r.expire(ctx, r.db.DB, query, cutoff)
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

type transactionStarter interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

func (r *repository) expire(ctx context.Context, db transactionStarter, query, cutoff string) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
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
