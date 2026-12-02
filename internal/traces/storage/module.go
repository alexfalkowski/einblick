package storage

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the trace repository.
var Module = signal.Module(signal.Constructor(NewRepository))
