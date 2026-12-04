package site

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/logs"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/site/static"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes the browser features and shared MVC dependencies.
var Module = signal.Module(
	logs.Module,
	metrics.Module,
	traces.Module,
	static.Module,
	signal.Constructor(NewFileSystem),
	signal.Constructor(NewCatalog),
	signal.Constructor(NewLayout),
	signal.Constructor(NewAssets),
	signal.Register(func(router *http.Router) {
		router.HandleRoute("GET /{$}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
			res.Header().Set(http.LocationKey, "/logs")
			res.WriteHeader(http.StatusFound)
		}), http.WithRouteUnauthenticated())
	}),
)
