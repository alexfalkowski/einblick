package events

import "github.com/alexfalkowski/einblick/v2/internal/events/transport/http"

// Module registers deployment event intake with the selected storage backend.
var Module = http.Module
