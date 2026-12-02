package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const defaultRestoreTimeout = 15 * time.Second

// Config enables daily database backups to R2.
type Config struct {
	// R2 supplies the bucket and transfer credentials.
	R2 *r2.Config `yaml:"r2" json:"r2" toml:"r2" validate:"required"`

	// RestoreTimeout bounds startup recovery. A nil value uses 15 seconds.
	RestoreTimeout *time.Duration `yaml:"restore_timeout" json:"restore_timeout" toml:"restore_timeout" validate:"omitempty,gt=0"`

	// Workspace is an existing writable directory with space for one database copy.
	Workspace string `yaml:"workspace" json:"workspace" toml:"workspace" validate:"required"`

	// Prefix identifies the installation's backups within the bucket.
	Prefix string `yaml:"prefix" json:"prefix" toml:"prefix" validate:"required"`
}

// GetRestoreTimeout returns the startup recovery budget, defaulting to 15 seconds.
func (c *Config) GetRestoreTimeout() time.Duration {
	if c.RestoreTimeout == nil {
		return defaultRestoreTimeout
	}
	return *c.RestoreTimeout
}

// ObjectPrefix returns the R2 key prefix with exactly one trailing slash.
func (c *Config) ObjectPrefix() string {
	return strings.TrimRight(c.Prefix, "/") + "/"
}
