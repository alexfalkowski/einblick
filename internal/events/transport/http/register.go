package http

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/transport/http/events"
	"github.com/alexfalkowski/go-service/v3/transport/http/hooks"
)

// Register attaches the deployment event receiver when webhook signing is configured.
func Register(receiver *events.Receiver, webhook *hooks.Webhook, server *Server) {
	// Without a webhook, go-service would accept unsigned deliveries.
	if webhook != nil {
		receiver.Register(context.Background(), "/events", server.receive)
	}
}
