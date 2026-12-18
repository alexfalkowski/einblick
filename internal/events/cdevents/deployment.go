package cdevents

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/net/http/events"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/cdevents/sdk-go/pkg/api"
	v05 "github.com/cdevents/sdk-go/pkg/api/v05"
)

// ParseDeployment validates the CloudEvents binding and maps a deployment to an event for storage.
// The event's content shares the CloudEvent's data, which must remain read-only while the event is in use.
func ParseDeployment(cloud events.Event) (storage.Event, bool) {
	if cloud.SpecVersion() != events.VersionV1 || cloud.DataBase64 || !events.IsJSON(cloud) {
		return storage.Event{}, false
	}
	data := cloud.Data()
	event, err := v05.NewFromJsonBytes(data)
	if err != nil {
		return storage.Event{}, false
	}

	environment, artifact := deploymentTarget(event.GetSubjectContent())
	if environment == nil || !validDeployment(event) || !matchesEnvelope(cloud, event) {
		return storage.Event{}, false
	}

	var environmentSource *string
	if !strings.IsEmpty(environment.Source) {
		environmentSource = &environment.Source
	}
	return storage.Event{
		Metadata: storage.Metadata{
			EventTime: event.GetTimestamp(),
			Source:    cloud.Source(), ID: cloud.ID(), Type: cloud.Type(),
			ServiceName: event.GetSubjectId(), EnvironmentID: environment.Id,
			EnvironmentSource: environmentSource, ArtifactID: artifact,
		},
		Content: bytes.String(data),
	}, true
}

func deploymentTarget(content any) (*api.Reference, string) {
	switch content := content.(type) {
	case api.ServiceDeployedSubjectContentV0_3_0:
		return content.Environment, content.ArtifactId
	case api.ServiceUpgradedSubjectContentV0_3_0:
		return content.Environment, content.ArtifactId
	case api.ServiceRolledbackSubjectContentV0_3_0:
		return content.Environment, content.ArtifactId
	default:
		return nil, strings.Empty
	}
}

func matchesEnvelope(cloud events.Event, event api.CDEventReader) bool {
	return cloud.ID() == event.GetId() &&
		cloud.Source() == event.GetSource() &&
		cloud.Type() == event.GetType().String() &&
		cloud.Subject() == event.GetSubjectId() &&
		cloud.Time().Equal(event.GetTimestamp())
}

func validDeployment(event api.CDEventReader) bool {
	return event.GetVersion() == v05.SpecVersion &&
		query.UnixNanoseconds(event.GetTimestamp()).IsUint64() &&
		api.Validate(event) == nil
}
