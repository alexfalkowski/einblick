package site

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/events"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/site/root"
	"github.com/alexfalkowski/einblick/v2/internal/site/session"
	"github.com/alexfalkowski/einblick/v2/internal/site/static"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces"
	"github.com/alexfalkowski/einblick/v2/internal/site/version"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes the browser features and shared MVC dependencies.
var Module = signal.Module(
	// Register the version before the route modules parse the shared layout.
	version.Module,
	session.Module,
	logs.Module,
	metrics.Module,
	traces.Module,
	events.Module,
	static.Module,
	errors.Module,
	root.Module,
	signal.Constructor(NewFileSystem),
	signal.Constructor(NewCatalog),
	signal.Constructor(NewLayout),
	signal.Constructor(NewAssets),
)
