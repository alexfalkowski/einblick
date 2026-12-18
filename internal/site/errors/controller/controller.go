package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/response"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
)

// NewNotFound serves the partial view for in-page PUT requests and the full view otherwise.
func NewNotFound(full, partial *mvc.View) mvc.NotFoundController[model.NotFound] {
	return func(ctx context.Context) (*mvc.View, *model.NotFound) {
		header := meta.Response(ctx).Header()
		header.Set(http.CacheControlKey, "no-store")
		if response.SetPutFragment(ctx, "not-found") {
			return partial, nil
		}
		return full, nil
	}
}
