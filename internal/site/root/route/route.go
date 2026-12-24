package route

import (
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/token"
)

// Register redirects GET / to Logs and leaves unmatched paths to the site's 404 handler.
func Register(router *http.Router) {
	router.HandleRoute("GET /{$}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.Header().Set(http.LocationKey, "/logs")
		res.WriteHeader(http.StatusFound)
	}), http.WithRouteAuth(token.None))
}
