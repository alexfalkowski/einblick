package metrics

import "github.com/alexfalkowski/go-signal/v2"

// Module adapts the metric repository to the v1 query contract.
var Module = signal.Module(signal.Constructor(NewService))
