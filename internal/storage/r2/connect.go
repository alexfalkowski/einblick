package r2

import (
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/url"
	"github.com/alexfalkowski/go-service/v4/os"
	transporthttp "github.com/alexfalkowski/go-service/v4/transport/http"
	"github.com/alexfalkowski/go-service/v4/transport/http/breaker"
	"github.com/alexfalkowski/go-service/v4/transport/http/retry"
	"github.com/alexfalkowski/go-signal/v2"
)

// Connect resolves R2 credentials and opens independent stores for publication and discovery.
func Connect(lc signal.Lifecycle, cfg *Config, fs *os.FS) (*Store, *Store, error) {
	endpoint, err := url.ParseSecureURL(cfg.Client.Endpoint)
	if err != nil {
		return nil, nil, errors.Prefix("r2.client: http client endpoint", err)
	}

	options := []transporthttp.ClientOption{
		transporthttp.WithClientLifecycle(lc),
		transporthttp.WithClientFS(fs),
		transporthttp.WithClientTimeout(cfg.Client.Timeout),
		transporthttp.WithClientTLS(cfg.Client.TLS),
		transporthttp.WithClientBreaker(breaker.NewConfig(cfg.Client.Breaker)),
		transporthttp.WithClientRetry(retry.NewConfig(cfg.Client.Retry), canRetryRequest),
		transporthttp.WithClientRedirect(http.IgnoreRedirect),
	}

	writer, err := transporthttp.NewClient(options...)
	if err != nil {
		return nil, nil, errors.Prefix("r2.client", err)
	}

	reader, err := transporthttp.NewClient(options...)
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
