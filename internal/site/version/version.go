package version

import (
	"github.com/alexfalkowski/go-service/v4/env"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
)

// Register adds the serviceVersion function before the site's views are parsed.
func Register(functions mvc.FunctionMap, version env.Version) {
	functions["serviceVersion"] = version.String
}
