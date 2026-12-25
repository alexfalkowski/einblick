// Package response sets the headers used by browser query fragments.
package response

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
)

// SetFragment identifies a fragment so the browser can recognize its response.
func SetFragment(ctx context.Context, view string) {
	meta.Response(ctx).Header().Set("Einblick-View", view)
}

// SetPutFragment identifies a PUT fragment and reports whether the request uses PUT.
func SetPutFragment(ctx context.Context, view string) bool {
	partial := mvc.IsPut(ctx)
	if partial {
		SetFragment(ctx, view)
	}
	return partial
}

// PushQueryURL updates the browser address after a successful in-page query.
func PushQueryURL(ctx context.Context, url string) {
	if mvc.IsPut(ctx) && http.IsHTMX(meta.Request(ctx)) {
		meta.Response(ctx).Header().Set(http.HXPushURLKey, url)
	}
}
