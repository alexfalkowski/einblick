package route

import (
	"github.com/alexfalkowski/einblick/v2/internal/permission"
	"github.com/alexfalkowski/einblick/v2/internal/site/session/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/session/model"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// SignInPath is the public destination for browsers without a session.
const SignInPath = "/sign-in"

// Register leaves the site protected when the session store is disabled.
func Register(server *mvc.Server, session *controller.Session) {
	if session == nil {
		return
	}

	public := mvc.WithRouteAuth(auth.None)
	private := mvc.WithRouteAuth(auth.Session, permission.SiteSignOut)
	noStore := mvc.WithRouteCacheControl("no-store")
	form := server.NewFullView("session/view/sign-in.tmpl")

	server.Get(SignInPath, mvc.Action[model.SignIn]{Handle: session.Form(form)}, public, noStore)
	server.Post(SignInPath, mvc.Action[model.Redirect]{Handle: session.SignIn}, public, noStore, mvc.WithRouteRedirect("/logs"))
	server.Post("/sign-out", mvc.Action[model.Redirect]{Handle: session.SignOut}, private, mvc.WithRouteRedirect(SignInPath))
}
