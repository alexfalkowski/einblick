package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Metrics page and its query fragment.
func Register(server *mvc.Server, metrics *controller.Metrics) {
	full, partial := server.NewViewPair("metrics/view/metrics.tmpl")
	fullError, partialError := server.NewViewPair("metrics/view/error.tmpl")

	unauthenticated := mvc.WithRouteUnauthenticated()

	server.Get("/metrics", mvc.Action[model.Dashboard]{
		Handle: metrics.Controller(full),
		OnError: func(ctx context.Context, err error) (*mvc.View, *mvc.Error[model.Dashboard]) {
			response, timedOut := errors.Response[model.Dashboard](ctx, err)
			if timedOut {
				response.Model = metrics.TimeoutPage(meta.Request(ctx).URL.Query())
				return full, response
			}
			return fullError, response
		},
	}, unauthenticated)

	server.Put("/metrics", mvc.Action[model.Dashboard]{
		Handle:  metrics.Controller(partial),
		OnError: errors.NewHandler[model.Dashboard](partialError, "metrics.timed_out"),
	}, unauthenticated)
}
