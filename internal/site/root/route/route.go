package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/permission"
	"github.com/alexfalkowski/einblick/v2/internal/site/session"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
)

// Register redirects GET / to Logs and leaves unmatched paths to the site's 404 handler.
func Register(server *mvc.Server) {
	server.Redirect("/{$}", "/logs", http.StatusFound, session.Viewer(permission.SiteLogs)...)
}
