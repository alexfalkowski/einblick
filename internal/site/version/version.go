package version

import (
	"html/template"

	"github.com/alexfalkowski/go-service/v3/env"
)

// Register adds the serviceVersion function before the site's views are parsed.
func Register(functions template.FuncMap, version env.Version) {
	functions["serviceVersion"] = version.String
}
