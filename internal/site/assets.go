package site

import (
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// NewAssets loads the site's fingerprinted MVC bundles.
// An invalid stylesheet manifest or JavaScript module prevents the site from starting.
func NewAssets(fs io.FS) (*mvc.Assets, error) {
	assets := []mvc.Asset{
		{Name: "site.css", Manifest: "assets/site.css.tmpl"},
		{Name: "site.js", EntryPoint: "assets/scripts/site.js"},
	}

	return mvc.NewAssets(fs, "/assets", assets, mvc.WithStaticUnauthenticated())
}
