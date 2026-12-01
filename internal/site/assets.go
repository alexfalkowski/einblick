package site

import (
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// NewAssets loads the site's fingerprinted MVC bundles.
// A missing source or invalid manifest prevents the site from starting.
func NewAssets(fs io.FS) (*mvc.Assets, error) {
	assets := []mvc.Asset{
		{Name: "site.css", Manifest: "assets/site.css.tmpl"},
		{Name: "site.js", Manifest: "assets/site.js.tmpl"},
	}

	return mvc.NewAssets(fs, "/assets", assets, mvc.WithStaticUnauthenticated())
}
