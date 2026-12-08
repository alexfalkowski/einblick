package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/r2"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	defaultCompressor     = "zstd"
	defaultRestoreTimeout = 15 * time.Second
	defaultRetryDelay     = time.Minute
	maxBackupRetryDelay   = 15 * time.Minute
)

// Config enables daily database backups to R2.
type Config struct {
	// R2 supplies the bucket and transfer credentials.
	R2 *r2.Config `yaml:"r2" json:"r2" toml:"r2" validate:"required"`

	// Compressor selects zstd, s2, or snappy for new snapshots. An empty value uses zstd.
	Compressor string `yaml:"compressor" json:"compressor" toml:"compressor" validate:"omitempty,oneof=zstd s2 snappy"`

	// RestoreTimeout bounds startup recovery. A nil value uses 15 seconds.
	RestoreTimeout *time.Duration `yaml:"restore_timeout" json:"restore_timeout" toml:"restore_timeout" validate:"omitempty,gt=0"`

	// RetryDelay sets the first retry and overdue follow-up delay, capped at 15 minutes. A nil value uses one minute.
	RetryDelay *time.Duration `yaml:"retry_delay" json:"retry_delay" toml:"retry_delay" validate:"omitempty,gt=0"`

	// Workspace is an existing writable directory with space for one database copy.
	Workspace string `yaml:"workspace" json:"workspace" toml:"workspace" validate:"required"`

	// Prefix identifies the installation's backups within the bucket.
	Prefix string `yaml:"prefix" json:"prefix" toml:"prefix" validate:"required"`
}

// GetCompressor returns the codec for new snapshots, defaulting to zstd.
func (c *Config) GetCompressor() string {
	if strings.IsEmpty(c.Compressor) {
		return defaultCompressor
	}
	return c.Compressor
}

// GetRestoreTimeout returns the startup recovery budget, defaulting to 15 seconds.
func (c *Config) GetRestoreTimeout() time.Duration {
	if c.RestoreTimeout == nil {
		return defaultRestoreTimeout
	}
	return *c.RestoreTimeout
}

// GetRetryDelay returns the initial and overdue follow-up delay, capped at 15 minutes.
// A nil config or unset delay uses one minute.
func (c *Config) GetRetryDelay() time.Duration {
	if c == nil || c.RetryDelay == nil {
		return defaultRetryDelay
	}
	return min(*c.RetryDelay, maxBackupRetryDelay)
}

// ObjectPrefix returns the R2 key prefix with exactly one trailing slash.
func (c *Config) ObjectPrefix() string {
	return strings.TrimRight(c.Prefix, "/") + "/"
}
