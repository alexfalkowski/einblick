package protojson

import (
	"encoding/json"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
)

// Header encodes a resource, scope or descriptor for exact DuckDB comparisons.
// ProtoJSON whitespace can vary between binaries. Keep the stored key stable.
func Header(message proto.Message) (string, error) {
	var raw, compact bytes.Buffer
	if err := proto.NewJSON().Encode(&raw, message); err != nil {
		return "", err
	}
	if err := json.Compact(&compact, raw.Bytes()); err != nil {
		return "", err
	}
	return compact.String(), nil
}
