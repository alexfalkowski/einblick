package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/view"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register installs the localized MVC fallback for unmatched routes.
func Register(server *mvc.Server) {
	full, partial := view.NewNotFound(server)
	server.NotFound(controller.NewNotFound(full, partial))
}
