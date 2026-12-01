package traces

import "github.com/alexfalkowski/einblick/v2/internal/traces/storage"

// NewService adapts the repository shared by both transports and the site.
func NewService(repo storage.Repository) *Service {
	return &Service{repo: repo}
}

// Service exposes typed trace operations for both versioned transports.
type Service struct {
	repo storage.Repository
}
