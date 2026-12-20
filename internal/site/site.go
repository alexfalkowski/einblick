package site

import (
	"embed"

	"github.com/alexfalkowski/go-service/v3/i18n"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"golang.org/x/text/language"
)

//go:embed root/layout/*.tmpl
//go:embed errors/view/*.tmpl errors/assets/*.css
//go:embed activity/view/*.tmpl logs/view/*.tmpl metrics/view/*.tmpl traces/view/*.tmpl
//go:embed events/view/*.tmpl events/assets/*.css events/assets/*.js
//go:embed assets/*.tmpl assets/*.css assets/*.js
//go:embed assets/*/*.css assets/*/*.js
//go:embed activity/assets/*.css activity/assets/*.js
//go:embed logs/assets/*.css logs/assets/*.js
//go:embed metrics/assets/*.css metrics/assets/*.js
//go:embed traces/assets/*.css traces/assets/*.js
//go:embed locales/*.yaml
//go:embed static/favicon.png
var filesystem embed.FS

// NewFileSystem provides the embedded layouts, views, catalogs, and first-party assets.
func NewFileSystem() io.FS {
	return filesystem
}

// NewCatalog loads the embedded site messages with English as the fallback.
// Catalog loading errors prevent the site from starting.
func NewCatalog(fs io.FS) (*i18n.Catalog, error) {
	return i18n.NewCatalog(language.English, fs, "locales/*.yaml")
}

// NewLayout shares template definitions and lets error pages inline the site's
// embedded styles when the rate limiter also rejects asset requests.
func NewLayout() *mvc.Layout {
	return mvc.NewLayout("root/layout/full.tmpl", "root/layout/partial.tmpl",
		"root/layout/shared.tmpl", "assets/theme.css", "assets/query/layout.css",
		"errors/assets/status.css", "assets/responsive.css",
	)
}
