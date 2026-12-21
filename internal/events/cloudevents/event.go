// Package cloudevents converts structured JSON CloudEvents into storage events.
package cloudevents

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/cdevents"
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/net/http/events"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Parse preserves the envelope and original JSON data of a valid CloudEvent.
func Parse(cloud events.Event, received time.Time) (storage.Event, bool) {
	if !validJSONEvent(cloud) {
		return storage.Event{}, false
	}

	var extensions string
	if attributes := cloud.Extensions(); len(attributes) == 0 {
		extensions = "{}"
	} else {
		encoded, err := json.Marshal(attributes)
		if err != nil {
			return storage.Event{}, false
		}
		extensions = bytes.String(encoded)
	}

	metadata := storage.Metadata{
		SpecVersion: cloud.SpecVersion(), Type: cloud.Type(), Subject: cloud.Subject(),
		ID: cloud.ID(), Source: cloud.Source(), ReceivedTime: received,
		DataSchema: cloud.DataSchema(), DataContentType: cloud.DataContentType(),
		UsesReceivedTime: cloud.Context.AsV1().Time == nil,
	}
	if metadata.UsesReceivedTime {
		metadata.EventTime = received
	} else {
		metadata.EventTime = cloud.Time()
	}
	if !query.UnixNanoseconds(metadata.EventTime).IsUint64() {
		return storage.Event{}, false
	}

	data := cloud.Data()
	if cdevents.Matches(metadata.Type) && !cdevents.ReadMetadata(data, &metadata) {
		return storage.Event{}, false
	}
	return storage.Event{Metadata: metadata, Extensions: extensions, Content: bytes.String(data)}, true
}

func validJSONEvent(cloud events.Event) bool {
	return cloud.SpecVersion() == events.VersionV1 && cloud.Validate() == nil &&
		!cloud.DataBase64 && events.IsJSON(cloud) && (len(cloud.Data()) == 0 || json.Valid(cloud.Data()))
}
