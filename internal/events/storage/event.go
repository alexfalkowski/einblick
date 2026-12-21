package storage

import (
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

// ErrIdentityConflict reports that a retained event has different content.
var ErrIdentityConflict = errors.New("event identity already has different content")

// Event holds the CloudEvents context and original JSON data.
type Event struct {
	// Extensions holds the CloudEvents extension attributes as JSON.
	Extensions string

	// Content holds the JSON data, or an empty string when data is absent.
	Content string

	// Metadata contains the common fields used to identify, filter and display the event.
	Metadata Metadata
}

// Metadata describes an event and its service, environment and artifact context.
type Metadata struct {
	// EventTime determines ordering and retention. It defaults to receipt time.
	EventTime time.Time

	// ReceivedTime is when Einblick received the event. Replays preserve the stored value.
	ReceivedTime time.Time

	// EnvironmentSource is the source URI reference for the environment, if supplied.
	EnvironmentSource *string

	// Source is the producer-supplied event source and scopes ID for deduplication.
	Source string

	// ID is the producer-assigned identifier that stays the same across retries.
	ID string

	// Type identifies the event in its producer namespace.
	Type string

	// Subject identifies the entity in the context of Source.
	Subject string

	// SpecVersion is the CloudEvents version.
	SpecVersion string

	// CDVersion is the validated CDEvents spec version, when applicable.
	CDVersion string

	// DataSchema is the schema URI for the event data, if supplied.
	DataSchema string

	// DataContentType is the media type of the event data, if supplied.
	DataContentType string

	// ServiceName is the OpenTelemetry service.name associated with the event.
	ServiceName string

	// EnvironmentID identifies the associated environment within its source.
	EnvironmentID string

	// ArtifactID identifies the associated artifact by its package URL.
	ArtifactID string

	// UsesReceivedTime distinguishes omitted CloudEvents time from a producer timestamp.
	UsesReceivedTime bool
}
