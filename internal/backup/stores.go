package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-signal/v2"
)

// NewStores configures the backup connections and registers their shutdown hooks.
// A nil config disables remote backups and returns nil stores.
func NewStores(lc signal.Lifecycle, cfg *Config, fs *os.FS) (*Stores, error) {
	if cfg == nil {
		return nil, nil
	}

	publication, discovery, err := r2.Connect(lc, cfg.R2, fs)
	if err != nil {
		return nil, errors.Prefix("backup.r2", err)
	}
	return &Stores{publication: publication, discovery: discovery, prefix: strings.TrimRight(cfg.Prefix, "/") + "/"}, nil
}

// Stores holds the publication and discovery connections for one backup destination.
type Stores struct {
	publication *r2.Store
	discovery   *r2.Store
	prefix      string
}
