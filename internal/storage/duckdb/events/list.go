package events

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	duck "github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// List reads matching events with the shared query deadline and retention cutoff.
func (r *repository) List(ctx context.Context, filters storage.Query) (*storage.Events, error) {
	events, _, err := r.read(ctx, filters, false)
	return events, err
}

func (r *repository) ListWithActivity(ctx context.Context, filters storage.Query) (*storage.Events, *query.Activity, error) {
	return r.read(ctx, filters, true)
}

func (r *repository) read(ctx context.Context, filters storage.Query, includeActivity bool) (*storage.Events, *query.Activity, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, nil, err
	}

	var (
		events   *storage.Events
		activity *query.Activity
	)
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		start := filters.StartTime
		if start.Before(cutoff) {
			start = cutoff
		}
		if !includeActivity {
			events, err = r.events(ctx, r.db, filters, start, cutoff)
			return err
		}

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

type eventIdentity struct {
	// Source scopes the ID to the producing system.
	Source string `json:"source"`
	// EventID is the producer-assigned event identifier.
	EventID string `json:"id"`
}

func (r *repository) events(ctx context.Context, db duck.Reader, filters storage.Query, start, cutoff time.Time) (*storage.Events, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty

	position, err := query.NewKeysetCursor[eventIdentity](filters, token, filters.EndTime)
	if err != nil {
		return nil, err
	}

	if !strings.IsEmpty(token) && (strings.IsEmpty(position.ID.Source) || strings.IsEmpty(position.ID.EventID)) {
		return nil, query.ErrInvalidQuery
	}

	statement, args := r.eventStatement("queries/list_events.sql", filters, start,
		position.TimestampNS, position.ID.Source, position.ID.EventID, filters.PageSize+1)
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matches, err := readEvents(rows)
	if err != nil {
		return nil, err
	}

	events := &storage.Events{RetentionStart: cutoff}
	if len(matches) > filters.PageSize {
		events.Events = matches[:filters.PageSize]
		last := events.Events[len(events.Events)-1]

		events.NextPageToken, err = position.Token(last.EventTime, eventIdentity{Source: last.Source, EventID: last.ID})
		if err != nil {
			return nil, err
		}
	} else {
		events.Events = matches
	}
	return events, nil
}

func (r *repository) activity(ctx context.Context, db duck.Reader, filters storage.Query, start time.Time) (*query.Activity, error) {
	activity := query.NewActivity(start, filters.EndTime)
	statement, args := r.eventStatement("queries/event_activity.sql", filters, start, duck.ActivityArguments(activity)...)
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

func (r *repository) eventStatement(path string, filters storage.Query, start time.Time, extra ...any) (string, []any) {
	end := filters.EndTime.Add(-time.Nanosecond.Duration())
	args := []any{
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(end).String(),
		filters.Service, filters.Service, filters.Environment, filters.Environment,
		filters.Source, filters.Source, filters.Type, filters.Type, filters.Subject, filters.Subject, filters.ID, filters.ID,
	}
	statement := strings.Concat(r.statements.MustLookup("queries/filtered_events.sql"), "\n", r.statements.MustLookup(path))
	return statement, slices.Concat(args, extra)
}

func readEvents(rows *sql.Rows) ([]storage.Metadata, error) {
	var matches []storage.Metadata
	for rows.Next() {
		var (
			event              storage.Metadata
			occurred, received uint64
		)
		if err := rows.Scan(&occurred, &received, &event.EnvironmentSource,
			&event.Source, &event.ID, &event.Type, &event.ServiceName,
			&event.EnvironmentID, &event.ArtifactID, &event.Subject, &event.SpecVersion,
			&event.CDVersion, &event.DataSchema, &event.DataContentType, &event.UsesReceivedTime,
		); err != nil {
			return nil, err
		}

		event.EventTime, event.ReceivedTime = query.Timestamp(occurred), query.Timestamp(received)
		matches = append(matches, event)
	}
	return matches, rows.Err()
}
