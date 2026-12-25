package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/response"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/meta"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
)

// NewStatus selects a fragment for in-page requests and a full page for navigation.
func NewStatus(full, partial *mvc.View, status model.Status) mvc.ErrorController[model.Status] {
	return func(ctx context.Context) (*mvc.View, *model.Status) {
		header := meta.Response(ctx).Header()
		header.Set(http.CacheControlKey, "no-store")

		req := meta.Request(ctx)
		page := status
		page.Retry = page.Retry && req.Method == http.MethodGet
		page.RetryAfter = header.Get(http.RetryAfterKey)
		if mvc.IsPut(ctx) || http.IsHTMX(req) {
			response.SetFragment(ctx, "http-error")
			return partial, &page
		}
		return full, &page
	}
}
