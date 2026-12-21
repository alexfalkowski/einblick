package storage

import (
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Query selects events matching all supplied filters.
type Query struct {
	// StartTime is the inclusive start of the occurrence interval.
	StartTime time.Time
	// EndTime is the exclusive end of the occurrence interval.
	EndTime time.Time
	// Service exactly matches the recorded service name when supplied.
	Service string
	// Environment exactly matches the recorded environment ID when supplied.
	Environment string
	// Source matches the exact CloudEvents source when supplied.
	Source string
	// Type matches the full event type when supplied.
	Type string
	// Subject matches the exact CloudEvents subject when supplied.
	Subject string
	// ID matches the producer-assigned identifier across all sources unless Source is set.
	ID string
	// PageToken continues a previous query with identical filters and page size.
	PageToken string
	// PageSize uses the configured maximum when zero.
	PageSize int
}

// Prepare normalizes the bounds, applies the default page size and validates the query.
func (q *Query) Prepare(cfg *query.Config) error {
	q.StartTime, q.EndTime = q.StartTime.UTC(), q.EndTime.UTC()
	if err := cfg.ValidateRange(q.StartTime, q.EndTime); err != nil {
		return err
	}

	if q.PageSize == 0 {
		q.PageSize = cfg.MaxResults
	}
	if q.PageSize < 1 || q.PageSize > cfg.MaxResults {
		return query.ErrInvalidQuery
	}
	return nil
}

// Events holds events ordered by occurrence, source and ID, newest first.
type Events struct {
	// RetentionStart is the inclusive local cutoff used for this read.
	RetentionStart time.Time
	// NextPageToken continues this query and is empty at exhaustion.
	NextPageToken string
	// Events contains the metadata of matching events.
	Events []Metadata
}
