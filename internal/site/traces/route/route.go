package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// Register installs the Traces page, search results and activity fragment.
func Register(server *mvc.Server, traces *controller.Traces) {
	full, partial := server.NewViewPair("traces/view/traces.tmpl")
	fullError, partialError := server.NewViewPair("traces/view/error.tmpl")
	chartView := server.NewPartialView("activity/view/activity.tmpl")

	unauthenticated := mvc.WithRouteAuth(auth.None)
	cache := mvc.WithRouteCacheControl("no-store")

	server.Get("/traces", mvc.Action[model.TracePage]{
		Handle:    traces.Controller(full),
		OnFailure: errors.NewPageHandler[model.TracePage](fullError),
	}, unauthenticated, cache)

	server.Put("/traces", mvc.Action[model.TracePage]{
		Handle:    traces.Controller(partial),
		OnFailure: errors.NewFragmentHandler[model.TracePage](partialError),
	}, unauthenticated, cache)

	server.Get("/traces/activity", mvc.Action[activity.Fragment]{
		Handle:    traces.Activity(chartView),
		OnFailure: errors.NewFragmentHandler[activity.Fragment](partialError),
	}, unauthenticated, cache)
}
