package storage

import "github.com/alexfalkowski/go-signal/v2"

// Module constructs the metric repository.
var Module = signal.Module(signal.Constructor(NewRepository))
