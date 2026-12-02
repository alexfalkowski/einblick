package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/config"
	database "github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLogs creates the controller shared by the log routes.
func NewLogs(repo storage.Repository, cfg *database.Config, services config.Services) *Logs {
	return &Logs{repo: repo, services: services, maxRange: cfg.RecentRange()}
}

// Logs serves log results and activity using shared query dependencies.
type Logs struct {
	repo     storage.Repository
	services config.Services
	maxRange time.Duration
}

// Controller binds a full or partial logs view and its localized error view.
func (l *Logs) Controller(view, errorView *mvc.View) mvc.Controller[model.Results] {
	return func(ctx context.Context) (*mvc.View, *model.Results, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "logs-results")
		}

		if err := req.ParseForm(); err != nil {
			return errorView, nil, queryError(req, errors.Join(database.ErrInvalidQuery, err))
		}
		search, err := query.Parse(req.Form, time.Now(), l.maxRange)
		if err != nil {
			return errorView, nil, queryError(req, err)
		}

		results, err := l.readLogs(ctx, search)
		if err != nil {
			return errorView, nil, queryError(req, err)
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", results.QueryURL)
		}

		results.Services = l.services
		return view, results, nil
	}
}

func (l *Logs) readLogs(ctx context.Context, search query.Search) (*model.Results, error) {
	filters := search.Query()
	var (
		page    *storage.Page
		buckets *database.Activity
		err     error
	)
	if meta.Request(ctx).Method == http.MethodPut && strings.IsEmpty(filters.PageToken) {
		page, buckets, err = l.repo.ListWithActivity(ctx, filters)
	} else {
		page, err = l.repo.List(ctx, filters)
	}
	if err != nil {
		return nil, err
	}

	viewModel, err := model.NewLogs(ctx, search, page, l.maxRange)
	if err != nil {
		return nil, err
	}
	return &model.Results{Logs: viewModel, Activity: activity.New(buckets)}, nil
}
