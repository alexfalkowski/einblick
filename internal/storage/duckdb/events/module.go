package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides the same event repository to ingestion, queries and retention.
var Module = signal.Constructor(NewRepository, storageRepository)

func storageRepository(repo Repository) storage.Repository {
	return repo
}
