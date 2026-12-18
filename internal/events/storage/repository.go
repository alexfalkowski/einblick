package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
)

// Repository stores accepted events and lists retained deployment history.
type Repository interface {
	// Add commits the event and its shared metadata.
	Add(ctx context.Context, event Event) error
	// List reads matching deployments from local retention.
	List(ctx context.Context, filters Query) (*Events, error)
	// ListWithActivity reads the page and the counts for the whole search from one snapshot.
	ListWithActivity(ctx context.Context, filters Query) (*Events, *query.Activity, error)
}
