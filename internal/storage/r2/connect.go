package r2

import (
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/os"
	"github.com/alexfalkowski/go-service/v3/transport/http"
	"github.com/alexfalkowski/go-service/v3/transport/http/retry"
	"github.com/alexfalkowski/go-signal/v2"
)

// Connect resolves R2 credentials and opens independent stores for publication and discovery.
func Connect(lc signal.Lifecycle, cfg *Config, fs *os.FS) (*Store, *Store, error) {
	options := []http.ClientOption{
		http.WithClientLifecycle(lc),
		http.WithClientFS(fs),
		http.WithClientRetry(retry.NewConfig(cfg.Client.Retry), canRetryRequest),
	}

	writer, endpoint, err := http.NewClientFromConfig(cfg.Client, options...)
	if err != nil {
		return nil, nil, errors.Prefix("r2.client", err)
	}

	reader, _, err := http.NewClientFromConfig(cfg.Client, options...)
	if err != nil {
		return nil, nil, errors.Prefix("r2.client", err)
	}

	settings, err := cfg.Resolve(fs, endpoint)
	if err != nil {
		return nil, nil, err
	}

	publication, err := NewStore(settings, writer)
	if err != nil {
		return nil, nil, err
	}

	discovery, err := NewStore(settings, reader)
	if err != nil {
		return nil, nil, err
	}

	return publication, discovery, nil
}

func canRetryRequest(req *http.Request) bool {
	// Repeating an abort targets the same upload ID, even if R2 already discarded it.
	return retry.SafeMethods(req) || (req.Method == http.MethodDelete && req.URL.Query().Has("uploadId"))
}
