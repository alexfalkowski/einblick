package logger

import "github.com/alexfalkowski/go-service/v3/telemetry/logger"

// Attr is a structured attribute on a log message.
type Attr = logger.Attr

// Message is a log message with an optional error.
type Message = logger.Message

// NewText creates an informational log message.
func NewText(text string) Message {
	return logger.NewText(text)
}

// NewMessage creates a log message with an optional error.
func NewMessage(text string, err error) Message {
	return logger.NewMessage(text, err)
}

// String creates a string attribute.
func String(key, value string) Attr {
	return logger.String(key, value)
}

// Int creates an integer attribute.
func Int(key string, value int) Attr {
	return logger.Int(key, value)
}
