package metrics

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
)

func (r *repository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	return r.db.Expire(ctx, path, cutoff,
		r.statements.MustLookup("queries/expire_points.sql"),
		r.statements.MustLookup("queries/expire_captured_points.sql"),
		r.statements.MustLookup("queries/expire_descriptors.sql"),
		r.statements.MustLookup("queries/expire_scopes.sql"),
		r.statements.MustLookup("queries/expire_resources.sql"),
	)
}
