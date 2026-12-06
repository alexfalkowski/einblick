package health

import "github.com/alexfalkowski/go-service/v3/time"

// Config controls health checks and observers. It accepts durations such as "250ms", "5s" and "1m".
type Config struct {
	// Duration is the interval between health check executions.
	Duration time.Duration `yaml:"duration,omitempty" json:"duration,omitempty" toml:"duration,omitempty" validate:"gt=0"`
	// Timeout is the maximum time a health check can run.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gt=0"`
}
