package cdevents

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/cdevents/sdk-go/pkg/api"
)

func setDeployment(metadata *storage.Metadata, environment *api.Reference, artifactID string) bool {
	if environment == nil || strings.IsEmpty(artifactID) {
		return false
	}

	metadata.ServiceName = metadata.Subject
	metadata.EnvironmentID = environment.Id
	metadata.ArtifactID = artifactID
	if !strings.IsEmpty(environment.Source) {
		metadata.EnvironmentSource = &environment.Source
	}
	return true
}
