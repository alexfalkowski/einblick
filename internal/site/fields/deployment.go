package fields

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/go-service/v4/strings"
	v05 "github.com/cdevents/sdk-go/pkg/api/v05"
)

// Deployment presents the metadata shared by the Events view and Metrics charts.
type Deployment struct {
	storage.Metadata
}

// ActionLabel maps the supported CDEvents types to localized action labels.
func (d Deployment) ActionLabel() string {
	switch d.Type {
	case v05.ServiceDeployedEventType.String():
		return "events.deployed"
	case v05.ServiceUpgradedEventType.String():
		return "events.upgraded"
	case v05.ServiceRolledbackEventType.String():
		return "events.rolled_back"
	default:
		return strings.Empty
	}
}
