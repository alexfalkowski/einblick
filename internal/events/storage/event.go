package storage

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/time"
)

// ErrIdentityConflict reports that a retained event has different content.
var ErrIdentityConflict = errors.New("event identity already has different content")

// Event holds one accepted CDEvent together with its original payload.
type Event struct {
	// Metadata contains the common fields used to identify, filter and display the event.
	Metadata Metadata

	// Content is the original CDEvents JSON from the CloudEvents data field.
	Content string
}

// Metadata describes an event and its service, environment and artifact context.
type Metadata struct {
	// EventTime is the producer's occurrence time and determines retention.
	EventTime time.Time

	// ReceivedTime is when Einblick received the event. Replays preserve the stored value.
	ReceivedTime time.Time

	// EnvironmentSource is the source URI reference for the environment, if supplied.
	EnvironmentSource *string

	// Source is the producer-supplied event source and scopes ID for deduplication.
	Source string

	// ID is the producer-assigned identifier that stays the same across retries.
	ID string

	// Type is the versioned CDEvents type.
	Type string

	// ServiceName is the OpenTelemetry service.name associated with the event.
	ServiceName string

	// EnvironmentID identifies the associated environment within its source.
	EnvironmentID string

	// ArtifactID identifies the associated artifact by its package URL.
	ArtifactID string
}
