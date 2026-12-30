package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/session/model"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/transport/http/session"
)

// NewSession returns the browser session controller or nil when the store is disabled.
func NewSession(manager *session.Manager) *Session {
	if manager == nil {
		return nil
	}

	return &Session{manager: manager}
}

// Session serves the sign-in form and handles browser session changes.
type Session struct {
	manager *session.Manager
}

// Form supplies the CSRF proof for the public sign-in page.
func (s *Session) Form(view *mvc.View) mvc.Controller[model.SignIn] {
	return func(ctx context.Context) (*mvc.View, *model.SignIn, error) {
		proof, err := s.manager.CSRF(meta.Response(ctx), meta.Request(ctx))
		if err != nil {
			return nil, nil, err
		}

		return view, &model.SignIn{CSRFToken: proof}, nil
	}
}

// SignIn accepts credentials only from the form body.
func (s *Session) SignIn(ctx context.Context) (*mvc.View, *model.Redirect, error) {
	req := meta.Request(ctx)
	if err := req.ParseForm(); err != nil {
		return nil, nil, status.BadRequestError(err)
	}

	_, err := s.manager.Login(meta.Response(ctx), req, req.PostForm.Get("name"), req.PostForm.Get("password"))
	return nil, nil, err
}

// SignOut revokes the session before MVC redirects to sign-in.
func (s *Session) SignOut(ctx context.Context) (*mvc.View, *model.Redirect, error) {
	return nil, nil, s.manager.Logout(meta.Response(ctx), meta.Request(ctx))
}
