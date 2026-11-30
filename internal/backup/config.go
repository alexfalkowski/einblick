package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// Config enables daily database backups to R2.
type Config struct {
	// R2 supplies the bucket and transfer credentials.
	R2 *r2.Config `yaml:"r2" json:"r2" toml:"r2" validate:"required"`

	// Workspace is an existing writable directory with space for one database copy.
	Workspace string `yaml:"workspace" json:"workspace" toml:"workspace" validate:"required"`

	// Prefix identifies the installation's backups within the bucket.
	Prefix string `yaml:"prefix" json:"prefix" toml:"prefix" validate:"required"`
}

func (c *Config) objectPrefix() string {
	return strings.TrimRight(c.Prefix, "/") + "/"
}
