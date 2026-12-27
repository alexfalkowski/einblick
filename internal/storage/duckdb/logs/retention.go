package logs

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
)

func (r *repository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	return r.db.Expire(ctx, path, cutoff,
		r.statements.MustLookup("queries/expire_logs.sql"),
		r.statements.MustLookup("queries/expire_captured_logs.sql"),
		r.statements.MustLookup("queries/expire_log_scopes.sql"),
		r.statements.MustLookup("queries/expire_log_resources.sql"),
	)
}
