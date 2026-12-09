package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/controller"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Metrics page and its query fragment.
func Register(server *mvc.Server, page *controller.Metrics) {
	full, partial := server.NewViewPair("metrics/view/metrics.tmpl")
	fullError, partialError := server.NewViewPair("metrics/view/error.tmpl")

	server.Get("/metrics", errors.WithTimeout(page.Controller(full, fullError), "metrics.timed_out"), mvc.WithRouteUnauthenticated())
	server.Put("/metrics", page.Controller(partial, partialError), mvc.WithRouteUnauthenticated())
}
