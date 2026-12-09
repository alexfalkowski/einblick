package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/controller"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Traces page, search results and activity fragment.
func Register(server *mvc.Server, traces *controller.Traces) {
	full, partial := server.NewViewPair("traces/view/traces.tmpl")
	fullError, partialError := server.NewViewPair("traces/view/error.tmpl")
	activity := server.NewPartialView("activity/view/activity.tmpl")

	server.Get("/traces", errors.WithTimeout(traces.Controller(full, fullError), "traces.timed_out"), mvc.WithRouteUnauthenticated())
	server.Put("/traces", traces.Controller(partial, partialError), mvc.WithRouteUnauthenticated())
	server.Get("/traces/activity", traces.Activity(activity, partialError), mvc.WithRouteUnauthenticated())
}
