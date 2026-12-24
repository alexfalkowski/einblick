package static

import (
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/token"
)

// Register serves the browser favicon at its conventional URL.
func Register(server *mvc.Server) {
	server.StaticFile("/favicon.ico", "static/favicon.png", mvc.WithStaticAuth(token.None))
}
