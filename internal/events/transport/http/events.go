package http

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/cloudevents"
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/events"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (s *Server) receive(ctx context.Context, cloud events.Event) events.Result {
	event, ok := cloudevents.Parse(cloud, time.Now())
	if !ok {
		return events.NewHTTPResult(http.StatusBadRequest, "invalid or unsupported event")
	}

	switch err := s.repository.Add(ctx, event); {
	case errors.Is(err, storage.ErrIdentityConflict):
		return events.NewHTTPResult(http.StatusConflict, "event identity already has different content")
	case err != nil:
		return events.NewHTTPResult(http.StatusServiceUnavailable, "event could not be stored")
	default:
		return nil
	}
}
