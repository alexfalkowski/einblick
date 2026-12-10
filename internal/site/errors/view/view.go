package view

import "github.com/alexfalkowski/go-service/v3/net/http/mvc"

// NewNotFound returns the full page and in-page fragment for a missing address.
func NewNotFound(server *mvc.Server) (*mvc.View, *mvc.View) {
	return server.NewViewPair("errors/view/not_found.tmpl")
}
