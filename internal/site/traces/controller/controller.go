package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/services"
	site "github.com/alexfalkowski/einblick/v2/internal/site/errors"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/row"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/model"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewTraces creates the controller shared by the trace routes.
func NewTraces(repo storage.Repository, cfg *query.Config, configured services.Config) *Traces {
	return &Traces{
		config: cfg, repo: repo, services: configured.IDs(),
	}
}

// Traces serves trace search and lookup using shared query dependencies.
type Traces struct {
	config   *query.Config
	repo     storage.Repository
	services []string
}

// Controller binds a full or partial traces view.
func (t *Traces) Controller(view *mvc.View) mvc.Controller[model.TracePage] {
	return func(ctx context.Context) (*mvc.View, *model.TracePage, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "traces-results")
		}

		formErr := req.ParseForm()
		now, maxRange := time.Now(), t.config.RecentRange()
		search, err := filter.Parse(req.Form, now, maxRange)
		page := model.NewTracePage(search, t.services, t.config.RetentionStart(now), maxRange)
		if formErr != nil {
			return view, page, site.QueryError(errors.Join(query.ErrInvalidQuery, formErr))
		}
		if err != nil {
			return view, page, site.QueryError(err)
		}

		if err := t.readPage(ctx, page, search, partial); err != nil {
			return view, page, site.QueryError(err)
		}

		page.PrepareResponse()
		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", page.QueryURL)
		}
		return view, page, nil
	}
}

func (t *Traces) readPage(ctx context.Context, page *model.TracePage, search filter.Search, partial bool) error {
	if strings.IsEmpty(search.TraceID) {
		return t.readSearch(ctx, page, search, partial)
	}

	result, err := t.repo.Get(ctx, search.TraceID)
	if err != nil {
		return err
	}

	page.Results.Waterfall, err = row.NewWaterfall(ctx, search, result)
	if err != nil || partial {
		return err
	}

	err = t.readSearch(ctx, page, search.WithoutLookup(), partial)
	// Lookup can succeed independently of its saved search range.
	switch {
	case errors.Is(err, query.ErrTimeRangeTooWide):
		page.Results.Search = &model.SearchResults{ErrorLabel: "logs.date_range_too_wide"}
	case errors.Is(err, query.ErrExpiredRange):
		page.Results.Search = &model.SearchResults{ErrorLabel: "traces.expired_range"}
	default:
		return err
	}
	return nil
}

func (t *Traces) readSearch(ctx context.Context, page *model.TracePage, search filter.Search, partial bool) error {
	filters := search.Query()
	filters.IncludeInstanceIDs = true
	var (
		summaries *storage.TraceSummaries
		buckets   *query.Activity
		err       error
	)
	if !partial || strings.IsEmpty(filters.PageToken) {
		summaries, buckets, err = t.repo.ListWithActivity(ctx, filters)
	} else {
		summaries, err = t.repo.List(ctx, filters)
	}
	if err != nil {
		return err
	}

	page.SetSearch(search, summaries, buckets)
	return nil
}
