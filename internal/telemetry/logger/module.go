package logger

import (
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires the application logger and the shared stdout binding.
var Module = signal.Module(
	signal.Constructor(NewLogger),
	signal.Decorate(stdoutLogger),
)

// stdoutLogger keeps go-service middleware diagnostics on stdout.
func stdoutLogger(log *Logger) *logger.Logger {
	if log == nil {
		return nil
	}
	return log.stdout
}
