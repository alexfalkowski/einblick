package logs

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module wires log storage and diagnostics.
var Module = signal.Module(signal.Constructor(storage.NewRepository))
