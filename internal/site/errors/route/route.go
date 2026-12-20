package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/view"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// Register shares a fallback view pair for router, middleware and query errors.
// Route-specific query failures keep their own views.
func Register(server *mvc.Server) {
	full, partial := view.NewStatus(server)
	pages := map[int]model.Status{
		http.StatusBadRequest:            {Label: "request_error", Icon: "circle-alert"},
		http.StatusNotFound:              {Label: "not_found", Icon: "file-question-mark"},
		http.StatusMethodNotAllowed:      {Label: "method_not_allowed", Icon: "ban"},
		http.StatusGone:                  {Label: "expired_range", Icon: "calendar-x"},
		http.StatusRequestEntityTooLarge: {Label: "request_too_large", Icon: "file-warning"},
		http.StatusTooManyRequests:       {Label: "too_many_requests", Icon: "timer", Retry: true},
		http.StatusInternalServerError:   {Label: "server_error", Icon: "triangle-alert", Retry: true},
		http.StatusServiceUnavailable:    {Label: "service_unavailable", Icon: "server-off", Retry: true},
		http.StatusGatewayTimeout:        {Label: "request_timeout", Icon: "clock", Retry: true},
	}
	for code, page := range pages {
		server.Error(code, controller.NewStatus(full, partial, page))
	}
}
