package controller

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/model"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	database "github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
	"github.com/alexfalkowski/go-service/v3/net/http/mvc"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLogs creates the controller shared by the log routes.
func NewLogs(repo storage.Repository, cfg *database.Config, configured services.Config) *Logs {
	return &Logs{
		config: cfg, repo: repo, services: configured.IDs(),
	}
}

// Logs serves log results and activity using shared query dependencies.
type Logs struct {
	config   *database.Config
	repo     storage.Repository
	services []string
}

// Controller binds a full or partial logs view.
func (l *Logs) Controller(view *mvc.View) mvc.Controller[model.LogPage] {
	return func(ctx context.Context) (*mvc.View, *model.LogPage, error) {
		req, res := meta.Request(ctx), meta.Response(ctx)
		res.Header().Set("Cache-Control", "no-store")
		partial := req.Method == http.MethodPut
		if partial {
			res.Header().Set("Einblick-View", "logs-results")
		}

		if err := req.ParseForm(); err != nil {
			return nil, nil, queryError(req, errors.Join(database.ErrInvalidQuery, err))
		}
		search, err := query.Parse(req.Form, time.Now(), l.config.RecentRange())
		if err != nil {
			return nil, nil, queryError(req, err)
		}

		page, err := l.readLogs(ctx, search)
		if err != nil {
			return nil, nil, queryError(req, err)
		}

		if partial && req.Header.Get("Hx-Request") == "true" {
			res.Header().Set("Hx-Push-Url", page.QueryURL)
		}

		page.Services = l.services
		return view, page, nil
	}
}

// TimeoutPage builds the search controls with no rows or activity after a deadline.
func (l *Logs) TimeoutPage(form url.Values) *model.LogPage {
	now := time.Now()
	maxRange := l.config.RecentRange()

	search := query.RetrySearch(form, now, maxRange)
	return model.NewTimeoutPage(search, l.services, l.config.RetentionStart(now), maxRange)
}

func (l *Logs) readLogs(ctx context.Context, search query.Search) (*model.LogPage, error) {
	filters := search.Query()
	filters.IncludeInstanceIDs = true
	var (
		records *storage.LogRecords
		buckets *database.Activity
		err     error
	)
	if meta.Request(ctx).Method != http.MethodPut || strings.IsEmpty(filters.PageToken) {
		records, buckets, err = l.repo.ListWithActivity(ctx, filters)
	} else {
		records, err = l.repo.List(ctx, filters)
	}
	if err != nil {
		return nil, err
	}

	logs, err := model.NewLogs(ctx, search, records, l.config.RecentRange())
	if err != nil {
		return nil, err
	}
	return &model.LogPage{Logs: logs, Activity: activity.New(buckets, search.BucketURL)}, nil
}
