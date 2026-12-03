package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/transport/grpc"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes the metric repository and standard OTLP receiver.
var Module = signal.Module(
	storage.Module,
	signal.Constructor(grpc.NewServer),
	signal.Register(grpc.Register),
)
