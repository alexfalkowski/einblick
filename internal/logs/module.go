package logs

import "github.com/alexfalkowski/einblick/v2/internal/logs/transport/grpc"

// Module registers the standard OTLP receiver with the selected storage backend.
var Module = grpc.Module
