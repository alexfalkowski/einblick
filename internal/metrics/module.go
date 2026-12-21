package metrics

import "github.com/alexfalkowski/einblick/v3/internal/metrics/transport/grpc"

// Module registers the standard OTLP receiver with the selected storage backend.
var Module = grpc.Module
