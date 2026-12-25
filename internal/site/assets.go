package site

import (
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
)

// NewAssets loads the site's fingerprinted MVC bundles.
// An invalid stylesheet manifest or JavaScript module prevents the site from starting.
func NewAssets(fs io.FS) (*mvc.Assets, error) {
	assets := []mvc.Asset{
		{Name: "site.css", Manifest: "assets/site.css.tmpl"},
		{Name: "error.css", Manifest: "assets/error.css.tmpl"},
		{Name: "site.js", EntryPoint: "assets/site.js"},
	}

	return mvc.NewAssets(fs, "/assets", assets, mvc.WithStaticAuth(auth.None))
}
