package backup

import "github.com/alexfalkowski/go-service/v3/telemetry/tracer"

// NewTracer obtains the backup-scoped tracer from go-service's global provider.
func NewTracer() Tracer {
	return tracer.GetProvider().Tracer("github.com/alexfalkowski/einblick/v2/internal/database/backup")
}

// Tracer gives the backup tracer a distinct type for go-signal registration.
type Tracer tracer.Tracer
