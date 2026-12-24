package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Metrics page and its query fragment.
func Register(server *mvc.Server, metrics *controller.Metrics) {
	full, partial := server.NewViewPair("metrics/view/metrics.tmpl")
	fullError, partialError := server.NewViewPair("metrics/view/error.tmpl")

	unauthenticated := mvc.WithRouteAuth(http.AuthNone)
	cache := mvc.WithRouteCacheControl("no-store")

	server.Get("/metrics", mvc.Action[model.Dashboard]{
		Handle:    metrics.Controller(full),
		OnFailure: errors.NewPageHandler[model.Dashboard](fullError),
	}, unauthenticated, cache)

	server.Put("/metrics", mvc.Action[model.Dashboard]{
		Handle:    metrics.Controller(partial),
		OnFailure: errors.NewFragmentHandler[model.Dashboard](partialError),
	}, unauthenticated, cache)
}
