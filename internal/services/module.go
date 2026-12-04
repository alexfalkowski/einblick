package services

import "github.com/alexfalkowski/go-signal/v2"

// Module checks service selectors before startup.
var Module = signal.Module(signal.BeforeRegister(validateConfig))
