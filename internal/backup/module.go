package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides backup components and registers the publication worker.
var Module = signal.Module(
	signal.Constructor(NewStores, NewSnapshotRestore, NewRestore),
	signal.Constructor(NewRetention, NewWorkspace, NewSnapshotPublisher, NewPublisher, NewWorker),
	signal.Register(RegisterWorker),
)

// RegisterRestore appends the restore hook before DuckDB opens the live file.
// A nil restore skips registration.
func RegisterRestore(lc signal.Lifecycle, restore *Restore) {
	if restore == nil {
		return
	}

	lc.Append(signal.Hook{
		OnStart: func(ctx context.Context) error {
			_, err := restore.Run(ctx)
			return errors.Prefix("DuckDB restore failed", err)
		},
	})
}

// RegisterWorker appends the worker hooks. Register it after the migration hook.
func RegisterWorker(lc signal.Lifecycle, worker *Worker) {
	lc.Append(signal.Hook{
		OnStart: worker.Start,
		OnStop:  worker.Stop,
	})
}
