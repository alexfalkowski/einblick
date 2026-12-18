package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/model"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewEvents builds the controller for deployment history.
func NewEvents(repo storage.Repository, cfg *query.Config, configured services.Config) *Events {
	return &Events{repo: repo, config: cfg, services: configured.IDs()}
}

// Events serves the deployment history page and query results.
type Events struct {
	repo     storage.Repository
	config   *query.Config
	services []string
}

// Controller binds a full-page or in-page Events search.
func (e *Events) Controller(view *mvc.View) mvc.Controller[model.Page] {
	return func(ctx context.Context) (*mvc.View, *model.Page, error) {
		req, header := meta.Request(ctx), meta.Response(ctx).Header()

		partial := mvc.IsPut(ctx)
		if partial {
			header.Set("Einblick-View", "events-results")
		}

		if err := req.ParseForm(); err != nil {
			return view, nil, errors.QueryError(query.ErrInvalidQuery)
		}

		now, maxRange := time.Now(), e.config.RecentRange()

		search, err := filter.Parse(req.Form, now, maxRange)
		if err != nil {
			return view, nil, errors.QueryError(err)
		}

		page := model.NewPage(search, e.services, e.config.RetentionStart(now), maxRange)

		found, err := e.repo.List(ctx, search.Query())
		if err != nil {
			return view, page, errors.QueryError(err)
		}

		page.SetEvents(found)
		if partial && http.IsHTMX(req) {
			header.Set(http.HXPushURLKey, page.Navigation.Events)
		}
		return view, page, nil
	}
}
