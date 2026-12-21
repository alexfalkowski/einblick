package events

import "github.com/alexfalkowski/einblick/v3/internal/events/transport/http"

// Module registers event intake with the selected storage backend.
var Module = http.Module
