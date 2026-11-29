package storage

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the local log repository and its SQL.
var Module = signal.Module(signal.Constructor(loadStatements, newRepository))
