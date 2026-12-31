package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/permission"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/view"
	"github.com/alexfalkowski/einblick/v2/internal/site/session"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
)

// Register installs the Logs page, search results and activity fragment.
func Register(server *mvc.Server, logs *controller.Logs) {
	full, partial := view.NewLogs(server)
	fullError, partialError := view.NewQueryError(server)
	chartView := server.NewPartialView("activity/view/activity.tmpl")

	viewer := session.Viewer(permission.SiteLogs)

	server.Get("/logs", mvc.Action[model.LogPage]{
		Handle:    logs.Controller(full),
		OnFailure: errors.NewPageHandler[model.LogPage](fullError),
	}, viewer...)

	server.Put("/logs", mvc.Action[model.LogPage]{
		Handle:    logs.Controller(partial),
		OnFailure: errors.NewFragmentHandler[model.LogPage](partialError),
	}, viewer...)

	server.Get("/logs/activity", mvc.Action[activity.Fragment]{
		Handle:    logs.Activity(chartView),
		OnFailure: errors.NewFragmentHandler[activity.Fragment](partialError),
	}, viewer...)
}
