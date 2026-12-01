package fields

import (
	"strconv"

	"github.com/alexfalkowski/go-service/v3/strings"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
)

var resourceLabels = map[string]string{
	"service.name":                "logs.service",
	"service.version":             "logs.service_version",
	"service.instance.id":         "logs.instance_id",
	"host.id":                     "logs.host_id",
	"deployment.environment.name": "logs.environment",
}

// FromResource presents resource identity and attributes with their schema URL.
func FromResource(source *resource.Resource, schemaURL string) []Field {
	values := FromAttributes(source.GetAttributes())
	for i := range values {
		values[i].Label = resourceLabels[values[i].Name]
	}

	values = appendContextFields(values, schemaURL, source.GetDroppedAttributesCount())
	if refs := source.GetEntityRefs(); len(refs) > 0 {
		entities := make([]Value, len(refs))
		for i, ref := range refs {
			entity := appendContextFields(nil, ref.GetSchemaUrl(), 0)
			entity = append(entity, Field{Label: "logs.entity_type", Value: Value{Text: ref.GetType()}})
			entity = appendEntityKeys(entity, "logs.entity_id_keys", ref.GetIdKeys())
			entity = appendEntityKeys(entity, "logs.entity_description_keys", ref.GetDescriptionKeys())
			entities[i] = Value{Fields: entity, Label: "logs.map"}
		}
		values = append(values, Field{Label: "logs.entity_refs", Value: Value{Items: entities, Label: "logs.list"}})
	}
	return values
}

// FromScope presents instrumentation scope identity and attributes with their schema URL.
func FromScope(scope *common.InstrumentationScope, schemaURL string) []Field {
	var values []Field
	if name := scope.GetName(); !strings.IsEmpty(name) {
		values = append(values, Field{Label: "logs.scope_name", Value: Value{Text: name}})
	}
	if version := scope.GetVersion(); !strings.IsEmpty(version) {
		values = append(values, Field{Label: "logs.scope_version", Value: Value{Text: version}})
	}
	values = append(values, FromAttributes(scope.GetAttributes())...)
	return appendContextFields(values, schemaURL, scope.GetDroppedAttributesCount())
}

func appendContextFields(values []Field, schemaURL string, dropped uint32) []Field {
	if !strings.IsEmpty(schemaURL) {
		values = append(values, Field{Label: "logs.schema_url", Value: Value{Text: schemaURL}})
	}
	if dropped != 0 {
		count := strconv.FormatUint(uint64(dropped), 10)
		values = append(values, Field{Label: "logs.dropped_attributes", Value: Value{Text: count}})
	}
	return values
}

func appendEntityKeys(values []Field, label string, keys []string) []Field {
	if len(keys) == 0 {
		return values
	}

	items := make([]Value, len(keys))
	for i, key := range keys {
		items[i] = Value{Text: key}
	}
	return append(values, Field{Label: label, Value: Value{Items: items, Label: "logs.list"}})
}
