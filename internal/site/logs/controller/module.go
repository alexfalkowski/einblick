package controller

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the Logs controller to its routes.
var Module = signal.Module(signal.Constructor(NewLogs))
