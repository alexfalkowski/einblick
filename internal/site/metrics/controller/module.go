package controller

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the Metrics controller to its routes.
var Module = signal.Module(signal.Constructor(NewMetrics))
