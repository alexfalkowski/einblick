package controller

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the Traces controller to its routes.
var Module = signal.Module(signal.Constructor(NewTraces))
