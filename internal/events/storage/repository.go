package storage

import "github.com/alexfalkowski/go-service/v3/context"

// Repository stores accepted events and lists retained deployment history.
type Repository interface {
	// Add commits the event and its shared metadata.
	Add(ctx context.Context, event Event) error
	// List reads matching deployments from local retention.
	List(ctx context.Context, filters Query) (*Events, error)
}
