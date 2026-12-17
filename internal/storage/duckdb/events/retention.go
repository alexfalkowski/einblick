package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	cutoffNS := query.UnixNanoseconds(cutoff).String()
	if strings.IsEmpty(path) {
		statement := r.statements.MustLookup("queries/expire_events.sql")
		result, err := r.db.ExecContext(ctx, statement, cutoffNS)
		if err != nil {
			return 0, err
		}

		return result.RowsAffected()
	}

	var count int64
	err := r.db.ReadCopy(ctx, path, func(conn *sql.Conn, catalog string) error {
		statement := r.statements.MustLookup("queries/expire_captured_events.sql")
		statement = strings.ReplaceAll(statement, "snapshot_db.", catalog+".")
		result, err := conn.ExecContext(ctx, statement, cutoffNS)
		if err != nil {
			return err
		}

		count, err = result.RowsAffected()
		return err
	})
	return count, err
}
