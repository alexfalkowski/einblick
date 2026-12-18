package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// List reads matching deployments with the shared query deadline and retention cutoff.
func (r *repository) List(ctx context.Context, filters storage.Query) (*storage.Events, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, err
	}

	var events *storage.Events
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		events, err = r.deployments(ctx, filters, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return events, nil
}

type deploymentIdentity struct {
	// Source scopes the ID to the producing system.
	Source string `json:"source"`
	// EventID is the producer-assigned event identifier.
	EventID string `json:"id"`
}

func (r *repository) deployments(ctx context.Context, filters storage.Query, cutoff time.Time) (*storage.Events, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty

	position, err := query.NewKeysetCursor[deploymentIdentity](filters, token, filters.EndTime)
	if err != nil {
		return nil, err
	}

	if !strings.IsEmpty(token) && (strings.IsEmpty(position.ID.Source) || strings.IsEmpty(position.ID.EventID)) {
		return nil, query.ErrInvalidQuery
	}

	var start time.Time
	if filters.StartTime.Before(cutoff) {
		start = cutoff
	} else {
		start = filters.StartTime
	}
	end := filters.EndTime.Add(-time.Nanosecond.Duration())

	statement := r.statements.MustLookup("queries/list_events.sql")
	rows, err := r.db.QueryContext(ctx, statement,
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(end).String(),
		filters.Service, filters.Service, filters.Environment, filters.Environment,
		position.TimestampNS, position.ID.Source, position.ID.EventID, filters.PageSize+1,
	)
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

func readDeployments(rows *sql.Rows) ([]storage.Metadata, error) {
	var deployments []storage.Metadata
	for rows.Next() {
		var deployment storage.Metadata
		var occurred, received uint64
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
