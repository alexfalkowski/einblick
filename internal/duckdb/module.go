package duckdb

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the local database to health checks and signal repositories.
var Module = signal.Module(
	signal.Constructor(NewDB),
	signal.Register(register),
)

func register(lc signal.Lifecycle, db *DB) {
	lc.Append(signal.Hook{OnStart: db.Start, OnStop: db.Stop})
}
