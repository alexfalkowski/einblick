package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/view"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs GET /logs for the full page and PUT /logs for partial updates.
// Both routes use the shared repository for query validation and execution.
func Register(server *mvc.Server, repo storage.Repository, cfg *storage.Config) {
	full, partial := view.NewLogs(server)
	fullError, partialError := view.NewQueryError(server)

	recentRange := cfg.RecentRange()
	server.Get("/logs", controller.NewLogs(repo, recentRange, full, fullError), mvc.WithRouteUnauthenticated())
	server.Put("/logs", controller.NewLogs(repo, recentRange, partial, partialError), mvc.WithRouteUnauthenticated())

	activity := server.NewPartialView("logs/view/activity.tmpl")
	server.Get("/logs/activity", controller.NewActivity(repo, recentRange, activity, partialError), mvc.WithRouteUnauthenticated())
}
