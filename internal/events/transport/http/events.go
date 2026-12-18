package http

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/cdevents"
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/events"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (s *Server) receive(ctx context.Context, cloud events.Event) events.Result {
	received := time.Now()

	event, ok := cdevents.ParseDeployment(cloud)
	if !ok {
		return events.NewHTTPResult(http.StatusBadRequest, "invalid or unsupported deployment event")
	}
	event.Metadata.ReceivedTime = received

	switch err := s.repository.Add(ctx, event); {
	case errors.Is(err, storage.ErrIdentityConflict):
		return events.NewHTTPResult(http.StatusConflict, "event identity already has different content")
	case err != nil:
		return events.NewHTTPResult(http.StatusServiceUnavailable, "deployment event could not be stored")
	default:
		return nil
	}
}
