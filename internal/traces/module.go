package traces

import (
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/einblick/v2/internal/traces/transport/grpc"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes local trace storage and registers the standard OTLP receiver.
var Module = signal.Module(
	signal.Constructor(storage.NewRepository, grpc.NewServer),
	signal.Register(grpc.Register),
)
