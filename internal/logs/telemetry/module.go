// Package telemetry instruments log ingestion and searches.
package telemetry

import "github.com/alexfalkowski/go-signal/v2"

// Module decorates the log repository with diagnostics.
var Module = signal.Module(signal.Decorate(NewLoggingRepository))
