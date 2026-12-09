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
func NewHandler[Model any](view *mvc.View, timeoutLabel string) mvc.ErrorHandler[Model] {
	return func(ctx context.Context, err error) (*mvc.View, *mvc.Error[Model]) {
		response, timedOut := Response[Model](ctx, err)
		if timedOut {
			response.Message = timeoutLabel
		}
		return view, response
	}
}

// Response builds the MVC error response and reports whether the query or request timed out.
// For timeouts it sets the response headers and leaves the message and model to the route.
func Response[Model any](ctx context.Context, err error) (*mvc.Error[Model], bool) {
	if errors.Is(err, context.DeadlineExceeded) {
		header := meta.Response(ctx).Header()
		header.Del("Hx-Push-Url")
		header.Set("Einblick-Query-Error", "timeout")
		return &mvc.Error[Model]{Code: http.StatusServiceUnavailable}, true
	}

	code := status.Code(err)
	return &mvc.Error[Model]{Code: code, Message: errors.SafeMessage(err, status.DefaultMessage(code))}, false
}
