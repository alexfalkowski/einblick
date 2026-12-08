package logs

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides the DuckDB repository to the signal's ingestion and query callers.
var Module = signal.Constructor(NewRepository, storageRepository)

func storageRepository(repo Repository) storage.Repository {
	return repo
}
