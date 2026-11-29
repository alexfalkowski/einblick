package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/r2"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-signal/v2"
)

type stores struct {
	publication *r2.Store
	discovery   *r2.Store
	prefix      string
}

func newStores(lc signal.Lifecycle, cfg *Config, fs *os.FS) (*stores, error) {
	if cfg == nil {
		return nil, nil
	}

	publication, discovery, err := r2.Connect(lc, cfg.R2, fs)
	if err != nil {
		return nil, errors.Prefix("backup.r2", err)
	}
	return &stores{publication: publication, discovery: discovery, prefix: strings.TrimRight(cfg.Prefix, "/") + "/"}, nil
}
