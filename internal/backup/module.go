package backup

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the snapshot stores and registers the publication worker.
var Module = signal.Module(
	signal.Constructor(newStores),
	signal.Register(registerWorker),
)
