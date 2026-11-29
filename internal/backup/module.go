package backup

import "github.com/alexfalkowski/go-signal/v2"

// Module wires optional snapshot publication into the database lifecycle.
var Module = signal.Module(signal.Constructor(newWorker), signal.Register(register))

func register(lc signal.Lifecycle, worker *worker) {
	if worker == nil {
		return
	}

	lc.Append(signal.Hook{
		OnStart: worker.start,
		OnStop:  worker.stop,
	})
}
