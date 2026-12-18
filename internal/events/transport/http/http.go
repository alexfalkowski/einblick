package http

import "github.com/alexfalkowski/einblick/v2/internal/events/storage"

// NewServer constructs the deployment event receiver over its repository.
func NewServer(repository storage.Repository) *Server {
	return &Server{repository: repository}
}

// Server acknowledges signed deployment events after local commit.
type Server struct {
	repository storage.Repository
}
