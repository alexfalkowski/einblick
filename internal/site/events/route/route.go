package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/model"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// Register installs the Events page and its search results fragment.
func Register(server *mvc.Server, events *controller.Events) {
	full, partial := server.NewViewPair("events/view/events.tmpl")
	fullError, partialError := server.NewViewPair("events/view/error.tmpl")
	unauthenticated, cache := mvc.WithRouteAuth(auth.None), mvc.WithRouteCacheControl("no-store")

	server.Get("/events", mvc.Action[model.Page]{
		Handle: events.Controller(full), OnFailure: errors.NewPageHandler[model.Page](fullError),
	}, unauthenticated, cache)
	server.Put("/events", mvc.Action[model.Page]{
		Handle: events.Controller(partial), OnFailure: errors.NewFragmentHandler[model.Page](partialError),
	}, unauthenticated, cache)
}
