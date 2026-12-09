package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the Traces page, search results and activity fragment.
func Register(server *mvc.Server, traces *controller.Traces) {
	full, partial := server.NewViewPair("traces/view/traces.tmpl")
	fullError, partialError := server.NewViewPair("traces/view/error.tmpl")
	chartView := server.NewPartialView("activity/view/activity.tmpl")

	const timeoutLabel = "traces.timed_out"
	onFullError := errors.NewHandler(fullError, timeoutLabel)
	onPartialError := errors.NewHandler(partialError, timeoutLabel)
	unauthenticated := mvc.WithRouteUnauthenticated()
	server.Get("/traces", mvc.Action[model.TracePage]{Handle: traces.Controller(full), OnError: onFullError}, unauthenticated)
	server.Put("/traces", mvc.Action[model.TracePage]{Handle: traces.Controller(partial), OnError: onPartialError}, unauthenticated)
	server.Get("/traces/activity", mvc.Action[activity.Fragment]{Handle: traces.Activity(chartView), OnError: onPartialError}, unauthenticated)
}
