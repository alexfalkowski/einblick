package storage

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

// ErrIdentityConflict reports that a retained event has different content.
var ErrIdentityConflict = errors.New("event identity already has different content")

// Event is a confirmed deployment and its complete CDEvents JSON.
type Event struct {
	// EventTime is the producer's rollout occurrence time and determines retention.
	EventTime time.Time

	// ReceivedTime is when Einblick received the event. Replays preserve the stored value.
	ReceivedTime time.Time

	// EnvironmentSource is the source URI reference for the environment, if supplied.
	EnvironmentSource *string

	// Source is the producer-supplied event source and scopes ID for deduplication.
	Source string

	// ID is the producer-assigned identifier that stays the same across retries.
	ID string

	// Type is the versioned CDEvents type for the deployment, upgrade or rollback.
	Type string

	// ServiceName is the CDEvents subject ID and must match the OpenTelemetry service.name.
	ServiceName string

	// EnvironmentID identifies the rollout target within its environment source.
	EnvironmentID string

	// ArtifactID is the package URL of the artifact running after the rollout.
	ArtifactID string

	// Content is the original CDEvents JSON from the CloudEvents data field.
	Content string
}

// Repository commits confirmed deployments for the event receiver.
type Repository interface {
	Add(ctx context.Context, event Event) error
}
