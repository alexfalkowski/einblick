package storage

import "github.com/alexfalkowski/go-service/v3/time"

// Config bounds log queries and controls how long logs are retained locally.
type Config struct {
	// MaxResults is the largest page, and the page size when the caller omits it.
	MaxResults int `yaml:"max_results" json:"max_results" toml:"max_results" validate:"gt=0,lt=9223372036854775807"`

	// MaxRange is the maximum absolute event-time interval per query.
	MaxRange time.Duration `yaml:"max_range,omitempty" json:"max_range,omitempty" toml:"max_range,omitempty" validate:"gt=0"`

	// Timeout bounds queueing and database work together.
	Timeout time.Duration `yaml:"timeout,omitempty" json:"timeout,omitempty" toml:"timeout,omitempty" validate:"gt=0"`

	// Retention is the local event-time window. Zero uses seven days.
	Retention time.Duration `yaml:"retention,omitempty" json:"retention,omitempty" toml:"retention,omitempty" validate:"omitempty,gt=0"`
}

// RetentionStart returns the inclusive event-time cutoff at now.
func (c *Config) RetentionStart(now time.Time) time.Time {
	start := now.Add(-c.retention().Duration()).UTC()
	epoch := time.Unix(0).UTC()
	if start.Before(epoch) {
		return epoch
	}
	return start
}

// RecentRange is the longest rolling search available in the retained window.
func (c *Config) RecentRange() time.Duration {
	return min(c.MaxRange, c.retention())
}

func (c *Config) retention() time.Duration {
	if c.Retention == 0 {
		return 7 * 24 * time.Hour
	}
	return c.Retention
}
