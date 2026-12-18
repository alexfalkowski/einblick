package protojson

import (
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
)

// EqualStored compares a decoded retained message with the fields that an
// incoming message would preserve in storage.
func EqualStored(retained, incoming proto.Message) (bool, error) {
	if proto.Equal(retained, incoming) {
		return true, nil
	}

	stored, err := StoredFields(incoming)
	if err != nil {
		return false, err
	}
	return proto.Equal(retained, stored), nil
}

// StoredFields projects a message through ProtoJSON, which omits unknown wire fields.
func StoredFields(message proto.Message) (proto.Message, error) {
	codec := proto.NewJSON()
	var content bytes.Buffer
	if err := codec.Encode(&content, message); err != nil {
		return nil, err
	}

	stored := message.ProtoReflect().New().Interface()
	err := codec.Decode(&content, stored)
	return stored, err
}
