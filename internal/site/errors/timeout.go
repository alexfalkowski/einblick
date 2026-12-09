package errors

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
)

// WithTimeout makes a full-page controller return HTTP 503 and the given
// translation key when a query deadline expires. Cloudflare can then forward
// the localized error page.
func WithTimeout[M any](controller mvc.Controller[M], timeoutLabel string) mvc.Controller[M] {
	return func(ctx context.Context) (*mvc.View, *M, error) {
		view, model, err := controller(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			err = errors.Join(status.Error(http.StatusServiceUnavailable, timeoutLabel), err)
		}

		return view, model, err
	}
}
