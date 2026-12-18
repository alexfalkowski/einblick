package http

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/transport/http/events"
)

// Register attaches the deployment event receiver and requires a webhook verifier.
func Register(receiver *events.Receiver, server *Server) error {
	return receiver.Register(context.Background(), "/events", server.receive)
}
