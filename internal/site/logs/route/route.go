package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/view"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Logs page, search results and activity fragment.
func Register(server *mvc.Server, logs *controller.Logs) {
	full, partial := view.NewLogs(server)
	fullError, partialError := view.NewQueryError(server)
	chartView := server.NewPartialView("activity/view/activity.tmpl")

	const timeoutLabel = "logs.timed_out"
	unauthenticated := mvc.WithRouteUnauthenticated()

	server.Get("/logs", mvc.Action[model.LogPage]{
		Handle: logs.Controller(full),
		OnError: func(ctx context.Context, err error) (*mvc.View, *mvc.Error[model.LogPage]) {
			response, timedOut := errors.Response[model.LogPage](ctx, err)
			if timedOut {
				response.Model = logs.TimeoutPage(meta.Request(ctx).URL.Query())
				return full, response
			}
			return fullError, response
		},
	}, unauthenticated)

	server.Put("/logs", mvc.Action[model.LogPage]{
		Handle:  logs.Controller(partial),
		OnError: errors.NewHandler[model.LogPage](partialError, timeoutLabel),
	}, unauthenticated)

	server.Get("/logs/activity", mvc.Action[activity.Fragment]{
		Handle:  logs.Activity(chartView),
		OnError: errors.NewHandler[activity.Fragment](partialError, timeoutLabel),
	}, unauthenticated)
}
