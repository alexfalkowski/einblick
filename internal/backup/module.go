package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/backup/telemetry"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides backup components and registers the publication worker.
var Module = signal.Module(
	signal.Constructor(NewStores, NewRestore, NewWorker),
	signal.Register(RegisterWorker),
)

// RegisterRestore appends the restore hook before DuckDB opens the live file.
// A nil restore skips registration.
func RegisterRestore(lc signal.Lifecycle, restore *Restore, log *logger.Logger) {
	if restore == nil {
		return
	}

	logged := telemetry.NewLoggingRestore(restore.Run, log)
	lc.Append(signal.Hook{
		OnStart: logged.Run,
	})
}

// RegisterWorker appends the worker hooks. Register it after the migration hook.
func RegisterWorker(lc signal.Lifecycle, worker *Worker) {
	lc.Append(signal.Hook{
		OnStart: worker.Start,
		OnStop:  worker.Stop,
	})
}
