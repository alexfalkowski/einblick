package search

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
)

// NewReader uses the log repository's statements and shared query admission.
func NewReader(db *sql.DB, statements sql.Statements, config *query.Config, admission *query.Admission) *Reader {
	return &Reader{db: db, statements: statements, config: config, admission: admission}
}

// Reader reads log records and activity with the local retention cutoff.
type Reader struct {
	db         *sql.DB
	statements sql.Statements
	config     *query.Config
	admission  *query.Admission
}
