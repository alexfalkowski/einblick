package backup

import "github.com/alexfalkowski/go-signal/v2"

// Module restores the live database file and registers the publication worker.
var Module = signal.Module(
	signal.Constructor(NewSnapshotCompressor, NewStores, NewSnapshotRestore, NewRestore),
	signal.Constructor(NewRetention, NewWorkspace, NewSnapshotPublisher, NewTracer, NewPublisher, NewWorker),
	signal.BeforeRegister(RestoreSnapshot),
	signal.Register(RegisterWorker),
)

// RegisterWorker appends the worker hooks. Register it after the migration hook.
func RegisterWorker(lc signal.Lifecycle, worker *Worker) {
	lc.Append(signal.Hook{
		OnStart: worker.Start,
		OnStop:  worker.Stop,
	})
}
