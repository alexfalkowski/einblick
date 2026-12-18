package http

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/transport/http/events"
	"github.com/alexfalkowski/go-service/v3/transport/http/hooks"
)

// Register attaches the deployment event receiver when webhook signing is configured.
func Register(receiver *events.Receiver, webhook *hooks.Webhook, server *Server) {
	if webhook != nil {
		receiver.Register(context.Background(), "/events", server.receive)
	}
}

// NewServer constructs the deployment event receiver over its repository.
func NewServer(repository storage.Repository) *Server {
	return &Server{repository: repository}
}

// Server acknowledges signed deployment events after local commit.
type Server struct {
	repository storage.Repository
}
