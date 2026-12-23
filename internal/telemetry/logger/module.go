package logger

import (
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires the application logger into go-service request logging.
var Module = signal.Module(
	signal.Constructor(NewLogger),
	signal.Decorate(applicationLogger),
)

func applicationLogger(log *Logger) *logger.Logger {
	if log == nil {
		return nil
	}
	return log.application
}
