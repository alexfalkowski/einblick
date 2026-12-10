package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Traces page, search results and activity fragment.
func Register(server *mvc.Server, traces *controller.Traces) {
	full, partial := server.NewViewPair("traces/view/traces.tmpl")
	fullError, partialError := server.NewViewPair("traces/view/error.tmpl")
	chartView := server.NewPartialView("activity/view/activity.tmpl")

	const timeoutLabel = "traces.timed_out"
	unauthenticated := mvc.WithRouteUnauthenticated()

	server.Get("/traces", mvc.Action[model.TracePage]{
		Handle: traces.Controller(full),
		OnError: func(ctx context.Context, err error) (*mvc.View, *mvc.Error[model.TracePage]) {
			response, timedOut := errors.Response[model.TracePage](ctx, err)
			if timedOut {
				response.Model = traces.TimeoutPage(meta.Request(ctx).URL.Query())
				return full, response
			}
			return fullError, response
		},
	}, unauthenticated)

	server.Put("/traces", mvc.Action[model.TracePage]{
		Handle:  traces.Controller(partial),
		OnError: errors.NewHandler[model.TracePage](partialError, timeoutLabel),
	}, unauthenticated)

	server.Get("/traces/activity", mvc.Action[activity.Fragment]{
		Handle:  traces.Activity(chartView),
		OnError: errors.NewHandler[activity.Fragment](partialError, timeoutLabel),
	}, unauthenticated)
}
