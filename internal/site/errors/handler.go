package errors

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/http/status"
)

// QueryError maps repository errors to HTTP responses while preserving cancellation and deadlines.
func QueryError(err error) error {
	switch {
	case errors.Is(err, query.ErrExpiredRange):
		return status.SafeError(http.StatusGone, err)
	case errors.Is(err, query.ErrInvalidQuery):
		return status.SafeError(http.StatusBadRequest, err)
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return status.ServiceUnavailableError(err)
	}
}

// NewPageHandler uses the submitted page on a timeout when its results can be cleared.
// Otherwise it renders the supplied error view.
func NewPageHandler[Model any](view *mvc.View) mvc.FailureHandler[Model] {
	return func(ctx context.Context, failure mvc.Failure[Model]) (*mvc.View, *mvc.Error[Model]) {
		response, timedOut := failureResponse[Model](ctx, failure.Err)
		if !timedOut || failure.View == nil || failure.Model == nil {
			return view, response
		}

		page, ok := any(failure.Model).(interface{ ClearResults() })
		if !ok {
			return view, response
		}

		page.ClearResults()
		response.Model = failure.Model
		return failure.View, response
	}
}

// NewFragmentHandler renders localized failures in the supplied fragment.
func NewFragmentHandler[Model any](view *mvc.View) mvc.FailureHandler[Model] {
	return func(ctx context.Context, failure mvc.Failure[Model]) (*mvc.View, *mvc.Error[Model]) {
		response, _ := failureResponse[Model](ctx, failure.Err)
		return view, response
	}
}

func failureResponse[Model any](ctx context.Context, err error) (*mvc.Error[Model], bool) {
	if errors.Is(err, context.DeadlineExceeded) {
		header := meta.Response(ctx).Header()
		header.Del(http.HXPushURLKey)
		header.Set("Einblick-Query-Error", "timeout")
		return &mvc.Error[Model]{Code: http.StatusServiceUnavailable, Message: "site.query_timed_out"}, true
	}

	code := status.Code(err)
	message := errors.SafeMessage(err, status.DefaultMessage(code))
	return &mvc.Error[Model]{Code: code, Message: message}, false
}
