package http

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/logs"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/traces"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/rpc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// Register exposes the generated query methods on the shared HTTP RPC server.
func Register(server *Server) {
	server.Route(v1.Service_ListLogs_FullMethodName, server.ListLogs, http.WithRouteAuth(auth.Opaque))
	server.Route(v1.Service_ListTraces_FullMethodName, server.ListTraces, http.WithRouteAuth(auth.Opaque))
	server.Route(v1.Service_GetTrace_FullMethodName, server.GetTrace, http.WithRouteAuth(auth.Opaque))
	server.Route(v1.Service_ListMetrics_FullMethodName, server.ListMetrics, http.WithRouteAuth(auth.Opaque))
	server.Route(v1.Service_QueryMetrics_FullMethodName, server.QueryMetrics, http.WithRouteAuth(auth.Opaque))
}

// NewServer delegates query behavior to the shared versioned operation.
func NewServer(server *rpc.Server, logs *logs.Service, traces *traces.Service, metrics *metrics.Service) *Server {
	return &Server{logs: logs, traces: traces, metrics: metrics, Server: server}
}

// Server adapts the query operation to HTTP RPC requests and safe errors.
type Server struct {
	logs    *logs.Service
	traces  *traces.Service
	metrics *metrics.Service

	// Server supplies shared routing, decoding and content negotiation.
	*rpc.Server
}
