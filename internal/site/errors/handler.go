package errors

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
)

// NewHandler selects the route's error view and uses timeoutLabel for query and request deadlines.
func NewHandler(view *mvc.View, timeoutLabel string) mvc.ErrorHandler {
	return func(ctx context.Context, err error) (*mvc.View, *mvc.Error) {
		if errors.Is(err, context.DeadlineExceeded) {
			header := meta.Response(ctx).Header()
			header.Del("Hx-Push-Url")
			header.Set("Einblick-Query-Error", "timeout")
			return view, &mvc.Error{Code: http.StatusServiceUnavailable, Message: timeoutLabel}
		}

		code := status.Code(err)
		return view, &mvc.Error{Code: code, Message: errors.SafeMessage(err, status.DefaultMessage(code))}
	}
}
