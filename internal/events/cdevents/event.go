// Package cdevents validates CDEvents and extracts metadata from their subjects.
package cdevents

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/cdevents/sdk-go/pkg/api"
	v05 "github.com/cdevents/sdk-go/pkg/api/v05"
)

// Matches reports whether the CloudEvent type belongs to a standard or custom CDEvents namespace.
func Matches(eventType string) bool {
	return strings.HasPrefix(eventType, api.EventTypeRoot+".") || strings.HasPrefix(eventType, api.CustomEventTypeRoot+".")
}

// ReadMetadata validates the CDEvent against its CloudEvents envelope and records its version and subject details.
func ReadMetadata(data []byte, metadata *storage.Metadata) bool {
	event, err := v05.NewFromJsonBytes(data)
	if err != nil || metadata.UsesReceivedTime || event.GetVersion() != v05.SpecVersion ||
		!matchesEnvelope(metadata, event) || api.Validate(event) != nil {
		return false
	}

	metadata.CDVersion = event.GetVersion()
	return readSubject(event, metadata)
}

func matchesEnvelope(metadata *storage.Metadata, event api.CDEventReader) bool {
	var eventType api.CDEventType
	if custom, ok := event.(*v05.CustomTypeEvent); ok {
		// The SDK's custom event type is a placeholder. Its context holds the producer's type.
		eventType = custom.Context.GetType()
	} else {
		eventType = event.GetType()
	}

	return metadata.ID == event.GetId() &&
		metadata.Source == event.GetSource() &&
		metadata.Type == eventType.String() &&
		metadata.Subject == event.GetSubjectId() &&
		metadata.EventTime.Equal(event.GetTimestamp())
}

func readSubject(event api.CDEventReader, metadata *storage.Metadata) bool {
	switch event := event.(type) {
	case *v05.ServiceDeployedEvent:
		return setDeployment(metadata, event.Subject.Content.Environment, event.Subject.Content.ArtifactId)
	case *v05.ServiceUpgradedEvent:
		return setDeployment(metadata, event.Subject.Content.Environment, event.Subject.Content.ArtifactId)
	case *v05.ServiceRolledbackEvent:
		return setDeployment(metadata, event.Subject.Content.Environment, event.Subject.Content.ArtifactId)
	default:
		return true
	}
}
