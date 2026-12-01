package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/view"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Logs page, search results and activity fragment.
func Register(server *mvc.Server, logs *controller.Logs) {
	full, partial := view.NewLogs(server)
	fullError, partialError := view.NewQueryError(server)
	activity := server.NewPartialView("activity/view/activity.tmpl")

	server.Get("/logs", logs.Controller(full, fullError), mvc.WithRouteUnauthenticated())
	server.Put("/logs", logs.Controller(partial, partialError), mvc.WithRouteUnauthenticated())
	server.Get("/logs/activity", logs.Activity(activity, partialError), mvc.WithRouteUnauthenticated())
}
