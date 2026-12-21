package fields

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	v05 "github.com/cdevents/sdk-go/pkg/api/v05"
)

// Event presents the metadata shared by the Events view and Metrics charts.
type Event struct {
	// Metadata supplies the stored event type used to select the action label.
	storage.Metadata
}

// ActionLabel maps the supported CDEvents types to localized action labels.
func (e Event) ActionLabel() string {
	switch e.Type {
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
