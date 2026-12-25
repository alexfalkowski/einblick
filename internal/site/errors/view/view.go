package view

import "github.com/alexfalkowski/go-service/v4/net/http/mvc"

// NewStatus returns the full page and in-page fragment for an HTTP error.
func NewStatus(server *mvc.Server) (*mvc.View, *mvc.View) {
	return server.NewViewPair("errors/view/status.tmpl")
}
