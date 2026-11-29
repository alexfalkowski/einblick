package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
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

// NewLogs queries the log repository and prepares a model for the supplied
// full or partial view. The error view renders localized request failures.
func NewLogs(repo storage.Repository, maxRange time.Duration, view, errorView *mvc.View) mvc.Controller[model.Results] {
	return func(ctx context.Context) (*mvc.View, *model.Results, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "logs-results")
		}

		if err := req.ParseForm(); err != nil {
			return errorView, nil, queryError(req, errors.Join(storage.ErrInvalidQuery, err))
		}
		search, err := query.Parse(req.Form, time.Now(), maxRange)
		if err != nil {
			return errorView, nil, queryError(req, err)
		}

		filters := search.Query()
		var page *storage.Page
		var activity *storage.Activity
		if partial && strings.IsEmpty(filters.PageToken) {
			page, activity, err = repo.ListWithActivity(ctx, filters)
		} else {
			page, err = repo.List(ctx, filters)
		}
		if err != nil {
			return errorView, nil, queryError(req, err)
		}

		viewModel, err := model.NewLogs(ctx, search, page, maxRange)
		if err != nil {
			return errorView, nil, queryError(req, err)
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", viewModel.QueryURL)
		}

		return view, &model.Results{Logs: viewModel, Activity: model.NewActivity(activity)}, nil
	}
}
