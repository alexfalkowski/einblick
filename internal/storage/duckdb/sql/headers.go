package sql

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

// ResourceID reuses the full resource header within this signal.
func (s Statements) ResourceID(ctx context.Context, tx *sql.Tx, content string) (int64, error) {
	return s.headerID(ctx, tx, "queries/resource_id.sql", "queries/insert_resource.sql", content)
}

// ScopeID restricts scope reuse to the same resource, including its schema URL.
func (s Statements) ScopeID(ctx context.Context, tx *sql.Tx, resourceID int64, content string) (int64, error) {
	return s.headerID(ctx, tx, "queries/scope_id.sql", "queries/insert_scope.sql", resourceID, content)
}

func (s Statements) headerID(ctx context.Context, tx *sql.Tx, find, insert string, args ...any) (int64, error) {
	var id sql.NullInt64
	if err := tx.QueryRowContext(ctx, s.MustLookup(find), args...).Scan(&id); err != nil {
		return 0, err
	}
	if id.Valid {
		return id.Int64, nil
	}

	var created int64
	err := tx.QueryRowContext(ctx, s.MustLookup(insert), args...).Scan(&created)
	return created, err
}
