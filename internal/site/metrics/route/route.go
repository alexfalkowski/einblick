package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/model"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Metrics page and its query fragment.
func Register(server *mvc.Server, page *controller.Metrics) {
	full, partial := server.NewViewPair("metrics/view/metrics.tmpl")
	fullError, partialError := server.NewViewPair("metrics/view/error.tmpl")

	const timeoutLabel = "metrics.timed_out"
	onFullError := errors.NewHandler(fullError, timeoutLabel)
	onPartialError := errors.NewHandler(partialError, timeoutLabel)
	unauthenticated := mvc.WithRouteUnauthenticated()
	server.Get("/metrics", mvc.Action[model.Dashboard]{Handle: page.Controller(full), OnError: onFullError}, unauthenticated)
	server.Put("/metrics", mvc.Action[model.Dashboard]{Handle: page.Controller(partial), OnError: onPartialError}, unauthenticated)
}
