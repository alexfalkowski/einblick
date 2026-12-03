package storage

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"strconv"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/encoding/base64"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/slices"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// seriesKey is stored in metric_points.stream_identity. It groups points that
// have the same OTLP resource, scope, instrument and point attributes so that
// retries and cumulative calculations are matched within one series.
func (m *metricHeader) seriesKey(normalizedAttrs []*common.KeyValue) ([]byte, error) {
	if m.identity == nil {
		identity, err := m.instrumentKey()
		if err != nil {
			return nil, err
		}
		m.identity = identity
	}
	hash := sha256.New()
	hash.Write(m.identity)
	if err := json.NewEncoder(hash).Encode(keyAttributes(normalizedAttrs)); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

func (m *metricHeader) instrumentKey() ([]byte, error) {
	scope := m.scope
	resource := scope.resource
	if resource.attributes == nil {
		resource.attributes = keyAttributes(normalizedAttributes(resource.group.GetResource().GetAttributes()))
	}
	instrumentation := scope.group.GetScope()
	if scope.attributes == nil {
		scope.attributes = keyAttributes(normalizedAttributes(instrumentation.GetAttributes()))
	}
	hash := sha256.New()
	err := json.NewEncoder(hash).Encode(map[string]any{
		"resource":            resource.attributes,
		"resource_schema_url": resource.group.GetSchemaUrl(),
		"scope_name":          instrumentation.GetName(),
		"scope_version":       instrumentation.GetVersion(),
		"scope_attributes":    scope.attributes,
		"scope_schema_url":    scope.group.GetSchemaUrl(),
		"name":                m.metric.GetName(),
		"unit":                m.metric.GetUnit(),
		"kind":                m.kind,
		"temporality":         m.temporality,
		"monotonic":           m.monotonic,
	})
	if err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

func normalizePointAttributes(attrs []*common.KeyValue, exemplars []*metrics.Exemplar) {
	normalizeAttributes(attrs)
	for _, exemplar := range exemplars {
		normalizeAttributes(exemplar.GetFilteredAttributes())
	}
}

func normalizedAttributes(attrs []*common.KeyValue) []*common.KeyValue {
	list := proto.CloneOf(&common.KeyValueList{Values: attrs})
	normalizeAttributes(list.GetValues())
	return list.GetValues()
}

func keyAttributes(attrs []*common.KeyValue) []map[string]any {
	values := make([]map[string]any, len(attrs))
	for i, attr := range attrs {
		values[i] = map[string]any{
			"key": attr.GetKey(), "key_string_index": attr.GetKeyStrindex(),
		}
		if value := attr.GetValue(); value != nil {
			values[i]["value"] = keyValue(value)
		}
	}
	return values
}

// Keep distinct OTLP value types distinct in the key, including ints, doubles
// and their string spellings. JSON stores the doubles as strings to allow NaN and infinities.
func keyValue(value *common.AnyValue) any {
	switch field := value.GetValue().(type) {
	case *common.AnyValue_StringValue:
		return map[string]any{"string": field.StringValue}
	case *common.AnyValue_BoolValue:
		return map[string]any{"bool": field.BoolValue}
	case *common.AnyValue_IntValue:
		return map[string]any{"int": field.IntValue}
	case *common.AnyValue_DoubleValue:
		return map[string]any{"double": strconv.FormatFloat(field.DoubleValue, 'g', -1, 64)}
	case *common.AnyValue_BytesValue:
		return map[string]any{"bytes": base64.Encode(field.BytesValue)}
	case *common.AnyValue_ArrayValue:
		return map[string]any{"array": keyArray(field.ArrayValue.GetValues())}
	case *common.AnyValue_KvlistValue:
		return map[string]any{"key_value_list": keyAttributes(field.KvlistValue.GetValues())}
	case *common.AnyValue_StringValueStrindex:
		return map[string]any{"string_index": field.StringValueStrindex}
	default:
		return map[string]any{}
	}
}

func keyArray(items []*common.AnyValue) []any {
	values := make([]any, len(items))
	for i, item := range items {
		values[i] = keyValue(item)
	}
	return values
}

func normalizeAttributes(attrs []*common.KeyValue) {
	slices.SortStableFunc(attrs, func(a, b *common.KeyValue) int {
		return cmp.Compare(a.GetKey(), b.GetKey())
	})
	for _, attr := range attrs {
		normalizeValue(attr.GetValue())
	}
}

func normalizeValue(value *common.AnyValue) {
	switch content := value.GetValue().(type) {
	case *common.AnyValue_KvlistValue:
		normalizeAttributes(content.KvlistValue.GetValues())
	case *common.AnyValue_ArrayValue:
		for _, item := range content.ArrayValue.GetValues() {
			normalizeValue(item)
		}
	}
}

func encodeJSON(message proto.Message) (string, error) {
	content := bytes.NewBuffer(nil)
	err := proto.NewJSON().Encode(content, message)
	return content.String(), err
}
