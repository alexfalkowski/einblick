package search

import (
	"cmp"

	"github.com/alexfalkowski/go-service/v4/slices"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// traceHeaderIdentity gives equivalent attribute collections the same key while
// keeping the original typed header available for the response.
func traceHeaderIdentity(header proto.Message) (string, error) {
	canonical := proto.Clone(header)
	switch header := canonical.(type) {
	case *trace.ResourceSpans:
		normalizeAttributes(header.GetResource().GetAttributes())
	case *trace.ScopeSpans:
		normalizeAttributes(header.GetScope().GetAttributes())
	}
	encoded, err := proto.MarshalOptions{Deterministic: true}.Marshal(canonical)
	return string(encoded), err
}

func normalizeAttributes(attributes []*common.KeyValue) {
	slices.SortStableFunc(attributes, func(a, b *common.KeyValue) int {
		return cmp.Or(cmp.Compare(a.GetKey(), b.GetKey()), cmp.Compare(a.GetKeyStrindex(), b.GetKeyStrindex()))
	})
	for _, attr := range attributes {
		normalizeAttributeValue(attr.GetValue())
	}
}

func normalizeAttributeValue(value *common.AnyValue) {
	switch content := value.GetValue().(type) {
	case *common.AnyValue_KvlistValue:
		normalizeAttributes(content.KvlistValue.GetValues())
	case *common.AnyValue_ArrayValue:
		for _, element := range content.ArrayValue.GetValues() {
			normalizeAttributeValue(element)
		}
	}
}
