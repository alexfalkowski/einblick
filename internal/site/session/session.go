package session

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/session/route"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// Viewer requires a session and a grant for the requested page or fragment.
func Viewer(permission string) []mvc.RouteOption {
	return []mvc.RouteOption{mvc.WithRouteAuth(auth.Session, permission), mvc.WithSessionRedirect(route.SignInPath)}
}
