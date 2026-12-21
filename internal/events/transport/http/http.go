package http

import "github.com/alexfalkowski/einblick/v3/internal/events/storage"

// NewServer constructs the event receiver over its repository.
func NewServer(repository storage.Repository) *Server {
	return &Server{repository: repository}
}

// Server acknowledges signed events after local commit.
type Server struct {
	repository storage.Repository
}
