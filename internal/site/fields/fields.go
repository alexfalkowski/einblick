package fields

import (
	"encoding/base64"
	"strconv"

	"github.com/alexfalkowski/go-service/v3/strings"
	common "go.opentelemetry.io/proto/otlp/common/v1"
)

// Field represents a named metadata field or an attribute with its original key.
type Field struct {
	// Name is the original attribute key, when this field is an attribute.
	Name string

	// Label is the catalog key for a known field, or empty for a literal key.
	Label string

	// Value is the scalar or expandable value associated with the field.
	Value Value
}

// Value presents an OTLP value as selectable text or as an expandable collection.
type Value struct {
	// Text is the display value for a scalar, with string whitespace preserved.
	Text string

	// Label identifies a collection type, an encoded value, or a blank value.
	Label string

	// Items contains the elements of a list in their original order.
	Items []Value

	// Fields contains the entries of a map in their original order.
	Fields []Field
}

// FromAttributes presents the supplied attributes in their original order.
func FromAttributes(attributes []*common.KeyValue) []Field {
	fields := make([]Field, len(attributes))
	for i, attribute := range attributes {
		key := attribute.GetKey()

		var name string
		if strings.IsEmpty(key) && attribute.GetKeyStrindex() != 0 {
			name = "#" + strconv.FormatInt(int64(attribute.GetKeyStrindex()), 10)
		} else {
			name = key
		}

		fields[i] = Field{Name: name, Value: FromValue(attribute.GetValue())}
	}
	return fields
}

// FromValue preserves scalar values, nested lists, and key-value pairs for display.
func FromValue(value *common.AnyValue) Value {
	switch typed := value.GetValue().(type) {
	case *common.AnyValue_StringValue:
		return stringValue(typed.StringValue)
	case *common.AnyValue_BoolValue:
		return Value{Text: strconv.FormatBool(typed.BoolValue)}
	case *common.AnyValue_IntValue:
		return Value{Text: strconv.FormatInt(typed.IntValue, 10)}
	case *common.AnyValue_DoubleValue:
		return Value{Text: strconv.FormatFloat(typed.DoubleValue, 'g', -1, 64)}
	case *common.AnyValue_BytesValue:
		return Value{Text: base64.StdEncoding.EncodeToString(typed.BytesValue), Label: "logs.bytes"}
	case *common.AnyValue_StringValueStrindex:
		return Value{Text: strconv.FormatInt(int64(typed.StringValueStrindex), 10), Label: "logs.string_index"}
	case *common.AnyValue_ArrayValue:
		return listValue(typed.ArrayValue.GetValues())
	case *common.AnyValue_KvlistValue:
		return Value{Fields: FromAttributes(typed.KvlistValue.GetValues()), Label: "logs.map"}
	default:
		return Value{Label: "logs.empty_value"}
	}
}

func stringValue(text string) Value {
	if strings.IsEmpty(strings.TrimSpace(text)) {
		return Value{Text: text, Label: "logs.blank_value"}
	}
	return Value{Text: text}
}

func listValue(values []*common.AnyValue) Value {
	items := make([]Value, len(values))
	for i, value := range values {
		items[i] = FromValue(value)
	}
	return Value{Items: items, Label: "logs.list"}
}
