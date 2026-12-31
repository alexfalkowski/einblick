package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// List reads matching deployments with the shared query deadline and retention cutoff.
func (r *repository) List(ctx context.Context, filters storage.Query) (*storage.Events, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, err
	}

	var events *storage.Events
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		events, err = r.events(ctx, r.db, filters, effectiveStart(filters, cutoff), cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

// ListWithActivity reads matching deployments and their activity from one snapshot.
func (r *repository) ListWithActivity(ctx context.Context, filters storage.Query) (*storage.Events, *query.Activity, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, nil, err
	}

	var (
		events   *storage.Events
		activity *query.Activity
	)
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		start := effectiveStart(filters, cutoff)
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		events, err = r.events(ctx, tx, filters, start, cutoff)
		if err != nil {
			return err
		}

		activity, err = r.activity(ctx, tx, filters, start)
		if err != nil {
			return err
		}

		return tx.Commit()
	})
	if err != nil {
		return nil, nil, err
	}
	return events, activity, nil
}

func effectiveStart(filters storage.Query, cutoff time.Time) time.Time {
	if filters.StartTime.Before(cutoff) {
		return cutoff
	}
	return filters.StartTime
}

type deploymentIdentity struct {
	// Source scopes the ID to the producing system.
	Source string `json:"source"`
	// EventID is the producer-assigned event identifier.
	EventID string `json:"id"`
}

func (r *repository) events(ctx context.Context, db duck.Reader, filters storage.Query, start, cutoff time.Time) (*storage.Events, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty

	position, err := query.NewKeysetCursor[deploymentIdentity](filters, token, filters.EndTime)
	if err != nil {
		return nil, err
	}

	missingIdentity := strings.IsEmpty(position.ID.Source) || strings.IsEmpty(position.ID.EventID)
	if !strings.IsEmpty(token) && missingIdentity {
		return nil, query.ErrInvalidQuery
	}

	statement, args := r.deploymentStatement("queries/list_events.sql", filters, start,
		position.TimestampNS, position.ID.Source, position.ID.EventID, filters.PageSize+1)
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	deployments, err := readDeployments(rows)
	if err != nil {
		return nil, err
	}

	events := &storage.Events{Events: deployments, RetentionStart: cutoff}
	if len(deployments) > filters.PageSize {
		events.Events = deployments[:filters.PageSize]
		last := events.Events[len(events.Events)-1]

		events.NextPageToken, err = position.Token(last.EventTime, deploymentIdentity{Source: last.Source, EventID: last.ID})
		if err != nil {
			return nil, err
		}
	}
	return events, nil
}

func (r *repository) activity(ctx context.Context, db duck.Reader, filters storage.Query, start time.Time) (*query.Activity, error) {
	activity := query.NewActivity(start, filters.EndTime, 0)
	statement, args := r.deploymentStatement("queries/event_activity.sql", filters, start, duck.ActivityArguments(activity)...)
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := duck.ReadActivityCounts(activity, rows); err != nil {
		return nil, err
	}
	return activity, nil
}

func (r *repository) deploymentStatement(path string, filters storage.Query, start time.Time, extra ...any) (string, []any) {
	end := filters.EndTime.Add(-time.Nanosecond.Duration())
	args := []any{
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(end).String(),
		filters.Service, filters.Service, filters.Environment, filters.Environment,
	}
	statement := strings.Concat(r.statements.MustLookup("queries/filtered_events.sql"), "\n", r.statements.MustLookup(path))
	return statement, slices.Concat(args, extra)
}

func readDeployments(rows *sql.Rows) ([]storage.Metadata, error) {
	var deployments []storage.Metadata
	for rows.Next() {
		var (
			deployment         storage.Metadata
			occurred, received uint64
		)
		if err := rows.Scan(&occurred, &received, &deployment.EnvironmentSource,
			&deployment.Source, &deployment.ID, &deployment.Type, &deployment.ServiceName,
			&deployment.EnvironmentID, &deployment.ArtifactID,
		); err != nil {
			return nil, err
		}

		deployment.EventTime, deployment.ReceivedTime = query.Timestamp(occurred), query.Timestamp(received)
		deployments = append(deployments, deployment)
	}
	return deployments, rows.Err()
}
